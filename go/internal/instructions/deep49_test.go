package instructions

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeep49VisibleChanges(t *testing.T) {
	root := t.TempDir()
	put := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put(".git", "repo")
	put("AGENTS.md", "a")
	put("CLAUDE.md", "b")
	cfg := Defaults()
	cfg.MaxSource = 5
	var reader Reader
	var visible []Source
	next := func(want ...string) {
		t.Helper()
		out, err := reader.Compose(t.Context(), cfg, Homes{}, root, visible, nil)
		if err != nil || len(out.Source.Changes) != len(want) {
			t.Fatalf("想要 %v，收到 %d 项，错误 %v", want, len(out.Source.Changes), err)
		}
		for i, ch := range out.Source.Changes {
			if ch.Action != want[i] {
				t.Fatalf("变化 %d，想要 %s，得到 %s", i, want[i], ch.Action)
			}
		}
		if len(want) > 0 {
			visible = append(visible, out.Source)
		}
	}
	next("set", "set")
	next()
	put("AGENTS.md", "v2")
	put("CLAUDE.md", "too long")
	next()
	put("CLAUDE.md", " v2 ")
	next("replace", "remove")
	put("CLAUDE.md", "back")
	next("set")
	if err := os.Remove(filepath.Join(root, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	next("remove")
	next()
}
