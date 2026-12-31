package settings

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"dsh-lesson/internal/profile"
)

const ns = "probe"

type fixture struct {
	Schema, Model                *Schema
	Config, Clean, Base, Initial Fields
	SecretPaths                  []Secret
	Paths, Removed               []Op
	Invalid                      [][]json.RawMessage
	Redactions                   []struct {
		Node          *Schema
		Input, Output any
		Paths         []string
	}
}
type sample struct {
	fixture
	*Forms
	home string
	ed   *profile.Editor
}

func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func load(t *testing.T) sample {
	t.Helper()
	var f fixture
	b, e := os.ReadFile("../../../tests/fixtures/settings.json")
	check(t, e)
	check(t, json.Unmarshal(b, &f))
	home := t.TempDir()
	ed, e := profile.Open(t.Context(), profile.Options{Dir: home, Bundle: []profile.Row{
		{"id": ns, "name": "probe", "config": f.Config},
		{"id": profile.DefaultID, "name": "model", "config": f.Initial},
		{"id": "ui-settings", "name": "ui", "config": Fields{"score": 1}},
	}})
	check(t, e)
	t.Cleanup(ed.Close)
	forms := New(ed)
	t.Cleanup(forms.Close)
	_, e = forms.Register(ns, f.Schema)
	check(t, e)
	_, e = forms.Register(profile.DefaultID, f.Model)
	check(t, e)
	_, e = forms.Configure(profile.DefaultID, false)
	check(t, e)
	_, e = forms.Register("ui-settings", &Schema{Type: "object", Dict: map[string]*Schema{"score": {Type: "number", Meta: Fields{"volatile": true}}}})
	check(t, e)
	return sample{f, forms, home, ed}
}
func (f sample) read(id string) Descriptor {
	for _, d := range f.Describe() {
		if d.NS == id {
			return d
		}
	}
	return Descriptor{}
}
func (f sample) pick() Descriptor { return f.read(ns) }
func encoded(v any) string        { b, _ := json.Marshal(v); return string(b) }
func eq(t *testing.T, got, want any) {
	t.Helper()
	if encoded(got) != encoded(want) {
		t.Fatalf("got %s, want %s", encoded(got), encoded(want))
	}
}
func paths(v []Secret) []string {
	a := []string{}
	for _, r := range v {
		p := "-"
		if r.Set {
			p = "+"
		}
		a = append(a, p+strings.Join(r.Path, "/"))
	}
	slices.Sort(a)
	return a
}
func rev(n int) *int { return &n }
func TestSettingsForms(t *testing.T) {
	f := load(t)
	d := f.pick()
	eq(t, d.NS, ns)
	eq(t, d.AutoGenerate, true)
	eq(t, d.Revision, 0)
	eq(t, d.Applies, "live")
	eq(t, f.read(profile.DefaultID).AutoGenerate, false)
	eq(t, d.Value, f.Base)
	eq(t, d.Base, f.Base)
	eq(t, d.User, Fields{})
	eq(t, expand(d.Schema, d.Schema.UID), f.Clean)
	eq(t, paths(d.Secrets), paths(f.SecretPaths))
	d.Value["page"].(Fields)["accent"] = "purple"
	eq(t, f.pick().Value, f.Base)
	check(t, f.Update(t.Context(), ns, Fields{"wrap": "paper"}, rev(0)))
	next := f.pick()
	for _, name := range []string{"paper", "ribbon", "foil", "closed"} {
		if strings.Contains(encoded(next), name) {
			t.Fatal("private field escaped")
		}
	}
	eq(t, next.Value, f.Base)
	eq(t, next.Revision, 1)
}
func expand(s Wire, id int) Fields {
	source := s.Refs[id]
	row := Fields{}
	for k, v := range source {
		row[k] = v
	}
	if dict, ok := row["dict"].(map[string]int); ok {
		entries := Fields{}
		for k, i := range dict {
			entries[k] = expand(s, i)
		}
		row["dict"] = entries
	}
	for _, k := range []string{"inner", "sKey"} {
		if i, ok := row[k].(int); ok {
			row[k] = expand(s, i)
		}
	}
	return row
}
func TestSettingsLayers(t *testing.T) {
	f := load(t)
	c := t.Context()
	check(t, f.Update(c, ns, Fields{"page": Fields{"accent": "green"}, "score": 6, "tags": Fields{"b": "bee"}}, rev(0)))
	check(t, f.Update(c, ns, Fields{"score": 7}, rev(1)))
	eq(t, f.pick().User, Fields{"page": Fields{"accent": "green"}, "score": 7, "tags": Fields{"a": "a", "b": "bee"}})
	check(t, f.Replace(c, ns, Fields{"score": 5}, rev(2)))
	d := f.pick()
	eq(t, d.Value["score"], 5)
	eq(t, d.Base, f.Base)
	row, _ := f.ed.Lookup(ns)
	eq(t, row["config"].(Fields)["page"].(Fields)["host"], "closed")
	check(t, f.Mutate(c, ns, []Op{{Op: "unset", Path: []string{}}}, rev(3)))
	eq(t, f.pick().User, Fields{})
	eq(t, f.pick().Value, f.Base)
}
func TestSettingsPaths(t *testing.T) {
	f := load(t)
	c := t.Context()
	check(t, f.Mutate(c, ns, f.Paths, rev(0)))
	eq(t, f.pick().Value, Fields{"page": Fields{"accent": "red"}, "score": 4, "tags": Fields{"a": "a", "b": "extra"}, "tray": []Fields{{"name": "pot"}, {"name": "cup"}}})
	eq(t, paths(f.pick().Secrets), []string{"+tray/0/wrap", "+wrap", "-tray/1/wrap"})
	check(t, f.Mutate(c, ns, f.Removed, rev(1)))
	eq(t, f.pick().Value["tray"], []Fields{{"name": "cup"}})
	eq(t, f.pick().Value["page"], f.Base["page"])
	eq(t, f.pick().Value["tags"], f.Base["tags"])
	check(t, f.Mutate(c, ns, []Op{{Op: "set", Path: []string{}, Value: Fields{"page": Fields{"accent": "amber"}, "tags": Fields{"a": "a"}}}}, rev(2)))
	f.Base["page"] = Fields{"accent": "amber"}
	eq(t, f.pick().Value, f.Base)
}
func TestSettingsInvalid(t *testing.T) {
	f := load(t)
	c := t.Context()
	for i, v := range f.Invalid {
		var mode string
		check(t, json.Unmarshal(v[0], &mode))
		var err error
		if mode == "mutate" {
			var ops []Op
			check(t, json.Unmarshal(v[1], &ops))
			err = f.Mutate(c, ns, ops, nil)
		} else {
			var input Fields
			check(t, json.Unmarshal(v[1], &input))
			if mode == "update" {
				err = f.Update(c, ns, input, nil)
			} else {
				err = f.Replace(c, ns, input, nil)
			}
		}
		if err == nil {
			t.Fatalf("input %d accepted", i)
		}
		eq(t, f.pick().Value, f.Base)
		eq(t, f.pick().Revision, 0)
	}
	cycle := Fields{}
	cycle["x"] = cycle
	for _, v := range []any{math.Inf(1), math.NaN(), cycle, make(chan int)} {
		if f.Update(c, ns, Fields{"score": v}, nil) == nil {
			t.Fatal("invalid JSON accepted")
		}
	}
	if f.Update(c, "unknown", Fields{}, nil) == nil {
		t.Fatal("unknown plugin")
	}
}
func TestSettingsConflict(t *testing.T) {
	f := load(t)
	c := t.Context()
	eq(t, f.pick().Revision, 0)
	check(t, f.Update(c, ns, Fields{"score": 9}, rev(0)))
	conflict := func(expected int) {
		t.Helper()
		var ce *Conflict
		if !errors.As(f.Update(c, ns, Fields{"score": 12}, rev(expected)), &ce) || ce.Expected != expected || ce.Actual != expected+1 || ce.Error() != "SETTINGS_CONFLICT" {
			t.Fatalf("wanted stale revision %d", expected)
		}
	}
	conflict(0)
	f.Config["score"] = 11
	check(t, os.WriteFile(f.ed.Path(), []byte(encoded([]Fields{{"id": ns, "config": f.Config}})), 0600))
	conflict(1)
	eq(t, f.pick().Value["score"], 11)
}
func TestSettingsRedact(t *testing.T) {
	f := load(t)
	for _, v := range f.Redactions {
		before := encoded(v.Input)
		value, slots := RedactSecrets(v.Node, v.Input)
		eq(t, value, v.Output)
		eq(t, paths(slots), v.Paths)
		eq(t, encoded(v.Input), before)
	}
}
func TestSettingsPolicy(t *testing.T) {
	f := load(t)
	eq(t, f.pick().AutoGenerate, true)
	first, e := f.Configure(ns, false)
	check(t, e)
	eq(t, f.pick().AutoGenerate, false)
	eq(t, f.pick().Revision, 0)
	if _, e := f.Configure(ns, true); e == nil {
		t.Fatal("double register")
	}
	first()
	eq(t, f.pick().AutoGenerate, true)
	last, e := f.Configure(ns, false)
	check(t, e)
	first()
	eq(t, f.pick().AutoGenerate, false)
	last()
	eq(t, f.pick().Revision, 0)
	eq(t, f.pick().AutoGenerate, true)
}
func TestSettingsLegacy(t *testing.T) {
	f := load(t)
	path := filepath.Join(f.home, "settings.yaml")
	check(t, os.WriteFile(path, []byte("probe:\n  score: 7\nunknown: {}\nui-developer-tools:\n  score: 8\n"), 0600))
	result, err := f.ImportLegacy(t.Context(), f.home)
	check(t, err)
	eq(t, result, Imported{Applied: 2, Skipped: 1})
	eq(t, f.pick().Value["score"], 7)
	eq(t, f.read("ui-settings").Value["score"], 8)
	_, err = os.Stat(path + ".imported")
	check(t, err)
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("old marker")
	}
	check(t, os.WriteFile(path, []byte("probe:\n  score: 9\n"), 0600))
	if _, err := f.ImportLegacy(t.Context(), f.home); err == nil {
		t.Fatal("overwrote import")
	}
	eq(t, f.pick().Value["score"], 7)
}
func TestSettingsController(t *testing.T) {
	f := load(t)
	c := t.Context()
	opened := 0
	ctrl := Controller{Forms: f.Forms, OpenTextFile: func(ctx context.Context, path string) error { eq(t, path, f.ed.Path()); opened++; return nil }}
	doc := ctrl.Describe()
	eq(t, doc.Writable && doc.HasDocument, true)
	eq(t, len(doc.Namespaces), 3)
	d, e := ctrl.Write(c, "update", Request{NS: ns, Patch: Fields{"score": 5}, ExpectedRevision: rev(0)})
	check(t, e)
	eq(t, d.Value["score"], 5)
	_, err := ctrl.Write(c, "replace", Request{NS: ns, Section: Fields{}, ExpectedRevision: rev(0)})
	var cause *RemoteError
	if !errors.As(err, &cause) || err.Error() != "settings/conflict" {
		t.Fatal("wrong conflict")
	}
	eq(t, cause.Details, Fields{"ns": ns, "expected": 0, "actual": 1})
	_, err = ctrl.Write(c, "update", Request{NS: ns, Patch: Fields{"score": 100}})
	eq(t, err.Error(), "settings/rejected")
	_, err = ctrl.Write(c, "update", Request{Patch: Fields{}})
	eq(t, err.Error(), "gateway/bad-request")
	d, e = ctrl.Write(c, "replace", Request{NS: ns, Section: Fields{}, ExpectedRevision: rev(1)})
	check(t, e)
	eq(t, d.Value, f.Base)
	d, e = ctrl.Write(c, "mutate", Request{NS: ns, Ops: f.Paths, ExpectedRevision: rev(2)})
	check(t, e)
	eq(t, d.Value["score"], 4)
	check(t, ctrl.OpenSettingsDocument(c))
	stopped, cancel := context.WithCancel(c)
	cancel()
	eq(t, ctrl.OpenSettingsDocument(stopped).Error(), "gateway/cancelled")
	eq(t, opened, 1)
}
func TestSettingsLifecycle(t *testing.T) {
	f := load(t)
	var events []int
	f.OnUpdated(func(name string, n int) {
		if name == ns {
			events = append(events, n)
		}
	})
	f.pick()
	f.pick()
	write := func(items []Fields) {
		check(t, os.WriteFile(f.ed.Path(), []byte(encoded(items)), 0600))
		check(t, f.Reload(t.Context()))
	}
	write([]Fields{{"id": ns, "disabled": true}})
	eq(t, f.pick().NS, "")
	eq(t, f.pick().NS, "")
	write([]Fields{})
	eq(t, f.pick().Revision, 2)
	dispose, e := f.Configure(ns, false)
	check(t, e)
	f.pick()
	dispose()
	f.pick()
	f.Close()
	eq(t, len(f.Describe()), 0)
	eq(t, events, []int{0, 1, 2, 2, 2})
}
func TestSettingsConcurrent(t *testing.T) {
	f := load(t)
	f.pick()
	var group sync.WaitGroup
	done := make(chan error, 12)
	for i := range 12 {
		group.Go(func() { done <- f.Update(t.Context(), ns, Fields{"score": i + 6}, rev(0)) })
	}
	group.Wait()
	close(done)
	count := 0
	for err := range done {
		if err == nil {
			count++
		} else {
			var ce *Conflict
			if !errors.As(err, &ce) {
				t.Fatal(err)
			}
		}
	}
	eq(t, count, 1)
	eq(t, f.pick().Revision, 1)
	check(t, f.Update(t.Context(), ns, Fields{"tags": Fields{"__proto__": "paper", "constructor": "foil"}}, rev(1)))
	eq(t, f.pick().Value["tags"].(Fields)["__proto__"], "paper")
}
