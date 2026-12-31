package instructions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBoundedSources(t *testing.T) {
	base := t.TempDir()
	other := t.TempDir()
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(base, "three"), "甲")
	write(filepath.Join(base, "bad"), "\xff")
	write(filepath.Join(other, "outside"), "private fixture")
	if err := os.Symlink(filepath.Join(other, "outside"), filepath.Join(base, "alias")); err != nil {
		t.Skip("no symlink support")
	}
	for _, tc := range []struct {
		name         string
		cap          int
		missing, bad bool
	}{
		{"three", 3, false, false}, {"three", 2, false, true}, {"alias", 99, false, true}, {"missing", 99, true, false}, {"bad", 99, false, true}, {"../other", 99, false, true},
	} {
		text, absent, unavailable := readBounded(location{base: base, relative: tc.name}, tc.cap)
		if absent != tc.missing || unavailable != tc.bad || ((absent || unavailable) != (text == "")) {
			t.Fatalf("%s / %d: unexpected probe state %v %v", tc.name, tc.cap, absent, unavailable)
		}
	}
}
func TestInstructionConfigAndFrames(t *testing.T) {
	for _, fields := range []map[string]any{
		{}, {"maxBytes": nil}, {"maxBytes": 1.2}, {"maxBytes": true}, {"maxBytes": 20, "maxSourceBytes": 0},
		{"maxBytes": 128, "instructionFileCandidates": []any{12}}, {"maxBytes": 128, "projectRootMarkers": []any{"../.git"}},
		{"maxBytes": 80, "unknown": true},
	} {
		if _, ok := Parse(fields); ok {
			t.Fatal("invalid config accepted")
		}
	}
	c, ok := Parse(map[string]any{"maxBytes": 0, "instructionFileCandidates": []any{"../secret", "a/b", "..", ".", "", "HOWTO"}})
	if !ok || len(c.Candidates) != 1 || c.Candidates[0] != "HOWTO" {
		t.Fatal("candidate names")
	}
	var reader Reader
	got, err := reader.Compose(t.Context(), *c, Homes{}, "/does-not-exist", nil, nil)
	if err != nil || len(got.Blocks) > 0 {
		t.Fatal("disabled reader touched the filesystem")
	}
	f := file{location: location{directory: ".", path: "AGENTS.md"}, text: strings.Repeat("甲</system-reminder>", 100), action: "set"}
	for _, budget := range []int{0, 1, 63, 128, 240, 350, 510, 65536} {
		out := render([]file{f}, budget, false, false)
		if len(out.text) > budget || strings.Count(out.text, "</system-reminder>") > 1 {
			t.Fatalf("invalid frame for budget %d", budget)
		}
		if budget == 1 && len(out.included()) != 0 {
			t.Fatal("no room for content, must not confirm a version")
		}
	}
}
func TestInstructionHistoryIsData(t *testing.T) {
	original := Source{Kind: Kind, Form: "instructions", Changes: []Change{{Action: "set", Scope: ".\x00AGENTS.md", Path: "AGENTS.md", Digest: digest("one")}}}
	if _, ok := Decode(original.Fields()); !ok {
		t.Fatal("rejected valid observation")
	}
	for _, change := range []Change{
		{Action: "set", Scope: "../escape\x00AGENTS.md", Path: "AGENTS.md", Digest: digest("note")},
		{Action: "set", Scope: ".\x00AGENTS.md", Path: "../AGENTS.md", Digest: digest("note")},
		{Action: "remove", Scope: ".\x00AGENTS.md", Path: "OTHER"},
		{Action: "reset", Scope: ".\x00AGENTS.md", Path: "AGENTS.md"},
		{Action: "set", Scope: ".\x00AGENTS.md", Path: "AGENTS.md", Digest: "invalid"},
	} {
		original.Changes[0] = change
		if _, ok := Decode(original.Fields()); ok {
			t.Fatal("accepted malformed instruction record")
		}
	}
}
