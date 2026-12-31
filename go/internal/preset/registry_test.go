package preset

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"
)

type fixture struct {
	Base, Alt, Renew, Mixed, Broken Definition
	Views                           []View
	Invalid                         [][]any
	Events                          []Event
}

func assertOK(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func same(t *testing.T, x, y any) {
	t.Helper()
	a, _ := json.Marshal(x)
	b, _ := json.Marshal(y)
	if string(a) != string(b) {
		t.Fatalf("got %s want %s", a, b)
	}
}
func shop(t *testing.T) (*Registry, fixture) {
	t.Helper()
	raw, e := os.ReadFile("../../../tests/fixtures/presets.json")
	assertOK(t, e)
	var f fixture
	assertOK(t, json.Unmarshal(raw, &f))
	r := New(Defaults{Default: "store"}, map[string]Module{"cordis:merch": {Start: func(config, services Fields) (Contribution, error) {
		name, _ := config["tool"].(string)
		return Contribution{Tools: []string{name}, Sections: []string{"teaching:" + name}}, nil
	}}})
	t.Cleanup(r.Close)
	return r, f
}
func add(t *testing.T, r *Registry, d Definition) func() {
	t.Helper()
	off, e := r.Register(d)
	assertOK(t, e)
	t.Cleanup(off)
	return off
}
func mount(t *testing.T, r *Registry, name string) *Binding {
	t.Helper()
	b, e := r.Mount(name, "")
	assertOK(t, e)
	t.Cleanup(b.Close)
	return b
}
func assertTools(t *testing.T, b *Binding, tools ...string) {
	t.Helper()
	if !slices.Equal(b.Tools(), tools) {
		t.Fatal("unexpected tool selection", b.Tools())
	}
}
func TestPresetShape(t *testing.T) {
	r, f := shop(t)
	for _, bad := range f.Invalid {
		same(t, EntryListProblem(bad[0]), bad[1])
	}
	same(t, EntryListProblem(f.Mixed.Plugins), "")
	if _, e := r.Register(Definition{ID: "  ", Plugins: []any{}}); e == nil {
		t.Fatal("empty id")
	}
	add(t, r, f.Base)
	if _, e := r.Register(f.Base); e == nil {
		t.Fatal("duplicate id")
	}
}
func TestPresetRoster(t *testing.T) {
	r, f := shop(t)
	add(t, r, f.Base)
	add(t, r, f.Alt)
	add(t, r, f.Mixed)
	rows := r.List()
	var ids []string
	for _, item := range rows {
		ids = append(ids, item.ID)
		same(t, item.IsDefault, item.ID == "store")
	}
	same(t, ids, []string{"gift", "store", "mixed"})
	got, e := r.Resolve("")
	assertOK(t, e)
	same(t, got.ID, "store")
	r.SetDefault("gift")
	got, e = r.Resolve("")
	assertOK(t, e)
	same(t, got.ID, "gift")
	doc, e := r.ReadDocument("store")
	assertOK(t, e)
	same(t, doc.AgentPreset, "store")
	same(t, doc.Name, "Store")
	same(t, doc.Description, "Browse shelves")
	var plugins []any
	assertOK(t, yaml.Unmarshal([]byte(doc.Content), &plugins))
	same(t, plugins, f.Base.Plugins)
	if _, e = r.ReadDocument("missing"); !errors.Is(e, ErrNotFound) {
		t.Fatal("expected missing document")
	}
}
func TestPresetInvalid(t *testing.T) {
	r, f := shop(t)
	add(t, r, f.Base)
	add(t, r, f.Broken)
	m, e := r.Resolve("bad")
	assertOK(t, e)
	same(t, m.Broken, "row 1 row 1 names no plugin (a \"name\" string is required)")
	same(t, r.List()[1].Broken, m.Broken)
	if _, e := r.Acquire("bad"); !errors.Is(e, ErrInvalid) {
		t.Fatal("broken preset mounted")
	}
	if _, e := r.Resolve("none"); !errors.Is(e, ErrNotFound) {
		t.Fatal("absent definition")
	}
	same(t, len(r.Inventory()[1].Rows), 0)
	same(t, len(r.Inspect()), 1)
}
func TestPresetScope(t *testing.T) {
	r, f := shop(t)
	add(t, r, f.Base)
	add(t, r, f.Alt)
	a := mount(t, r, "")
	b := mount(t, r, "gift")
	child, err := a.ComposeFrom()
	assertOK(t, err)
	defer child.Close()
	assertTools(t, a, "stock")
	assertTools(t, b, "toy")
	assertTools(t, child, "stock")
	same(t, len(r.Inspect()), 2)
	assertOK(t, a.Select("gift", nil, nil))
	assertTools(t, a, "toy")
	assertTools(t, child, "stock")
	same(t, child.Sections(), []string{"teaching:stock"})
}
func TestPresetRenew(t *testing.T) {
	r, f := shop(t)
	off := add(t, r, f.Base)
	a := mount(t, r, "")
	off()
	same(t, len(r.List()), 0)
	same(t, len(r.Inspect()), 1)
	child, e := a.ComposeFrom()
	assertOK(t, e)
	off2 := add(t, r, f.Renew)
	off()
	b := mount(t, r, "")
	assertTools(t, a, "stock")
	assertTools(t, child, "stock")
	assertTools(t, b, "price")
	same(t, len(r.Inspect()), 2)
	assertOK(t, a.Select("store", nil, nil))
	assertTools(t, a, "price")
	same(t, len(r.Inspect()), 2)
	child.Close()
	same(t, len(r.Inspect()), 1)
	off2()
	a.Close()
	b.Close()
	same(t, len(r.Inspect()), 0)
}
func TestPresetLease(t *testing.T) {
	r, f := shop(t)
	off := add(t, r, f.Base)
	a, e := r.Acquire("")
	assertOK(t, e)
	b, e := r.Acquire("store")
	assertOK(t, e)
	same(t, a.Key(), b.Key())
	off()
	same(t, len(r.Inspect()), 1)
	a.Close()
	a.Close()
	same(t, len(r.Inspect()), 1)
	b.Close()
	same(t, len(r.Inspect()), 0)
}
func TestPresetSelect(t *testing.T) {
	r, f := shop(t)
	add(t, r, f.Base)
	add(t, r, f.Alt)
	a := mount(t, r, "")
	same(t, a.Selected(), "")
	var log []string
	save := func(id string) error { log = append(log, id); return nil }
	assertOK(t, a.Select("store", nil, save))
	assertOK(t, a.Select("store", nil, save))
	same(t, log, []string{"store"})
	assertOK(t, a.Select("gift", nil, save))
	same(t, a.Selected(), "gift")
	same(t, len(log), 2)
	if !errors.Is(a.Select("store", func() bool { return true }, save), ErrLocked) {
		t.Fatal("cannot select after turn")
	}
	assertTools(t, a, "toy")
}
func TestPresetQueue(t *testing.T) {
	r, f := shop(t)
	add(t, r, f.Base)
	add(t, r, f.Alt)
	a := mount(t, r, "")
	if !errors.Is(a.Select("missing", nil, nil), ErrNotFound) {
		t.Fatal("missing selection")
	}
	var log []string
	started, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 2)
	save := func(name string) error {
		if name == "gift" {
			close(started)
			<-release
		}
		log = append(log, name)
		return nil
	}
	go func() { done <- a.Select("gift", nil, save) }()
	<-started
	go func() { done <- a.Select("store", nil, save) }()
	close(release)
	assertOK(t, <-done)
	assertOK(t, <-done)
	same(t, log, []string{"gift", "store"})
	same(t, a.Selected(), "store")
	assertTools(t, a, "stock")
}
func TestPresetProjection(t *testing.T) {
	_, f := shop(t)
	state := "store"
	for _, event := range f.Events {
		state = Project(state, event)
	}
	same(t, state, "gift")
	same(t, Project("", Event{}), "")
}
func TestPresetInventory(t *testing.T) {
	r, f := shop(t)
	add(t, r, f.Mixed)
	a := mount(t, r, "mixed")
	assertTools(t, a, "card")
	same(t, r.Inventory()[0].Rows, f.Views)
	same(t, r.Inspect()[0].Modules, []string{"cordis:merch"})
}
func TestPresetServices(t *testing.T) {
	disposed := 0
	r := New(Defaults{}, map[string]Module{
		"maker": {Start: func(_, _ Fields) (Contribution, error) {
			return Contribution{Services: Fields{"price": 3}, Close: func() { disposed++ }}, nil
		}},
		"use": {Requires: []string{"price"}, Start: func(_, services Fields) (Contribution, error) {
			if services["price"] != 3 {
				t.Fatal("missing dependency")
			}
			return Contribution{Tools: []string{"item3"}}, nil
		}},
	})
	defer r.Close()
	if _, e := r.Resolve(""); !errors.Is(e, ErrNoDefault) {
		t.Fatal("missing default")
	}
	add(t, r, Definition{ID: "incomplete", Plugins: []any{Fields{"name": "use"}}})
	a, _ := r.Resolve("incomplete")
	if a.Broken == "" {
		t.Fatal("dependency missing")
	}
	off := add(t, r, Definition{ID: "complete", Plugins: []any{Fields{"name": "use"}, Fields{"name": "maker", "isolate": Fields{"price": true}}}})
	b := mount(t, r, "complete")
	assertTools(t, b, "item3")
	same(t, b.Service("price"), 3)
	off()
	same(t, disposed, 0)
	b.Close()
	same(t, disposed, 1)
	add(t, r, Definition{ID: "leak", Plugins: []any{Fields{"name": "maker"}}})
	m, _ := r.Resolve("leak")
	if m.Broken == "" {
		t.Fatal("unisolated service accepted")
	}
	same(t, disposed, 2)
}
func TestPresetDisplay(t *testing.T) {
	translate := func(key string) string { return key }
	name, desc := Display(Metadata{ID: "minimal"}, translate)
	same(t, name, "presetMinimalName")
	same(t, desc, "presetMinimalDescription")
	name, desc = Display(Metadata{ID: "minimal", Name: "Shop"}, translate)
	same(t, name, "Shop")
	same(t, desc, "")
	name, desc = Display(Metadata{ID: "local", Description: "Description"}, translate)
	same(t, name, "local")
	same(t, desc, "Description")
}
func TestPresetConditional(t *testing.T) {
	_, f := shop(t)
	group := f.Mixed.Plugins[0].(Fields)
	group["disabled"] = Fields{"__jsExpr": "platform"}
	views := Flatten(f.Mixed.Plugins)
	same(t, views[0].Enabled, "conditional")
	same(t, views[1].Enabled, false)
	group["disabled"] = true
	views = Flatten(f.Mixed.Plugins)
	same(t, views[0].Enabled, false)
	same(t, views[1].Enabled, false)
}
func TestPresetParallelReaders(t *testing.T) {
	r, f := shop(t)
	retire := add(t, r, f.Base)
	a := mount(t, r, "")
	var group sync.WaitGroup
	for range 10 {
		group.Go(func() {
			for range 10 {
				child, e := a.ComposeFrom()
				if e != nil {
					t.Error(e)
					return
				}
				child.Tools()
				r.List()
				child.Close()
			}
		})
	}
	retire()
	add(t, r, f.Renew)
	assertOK(t, a.Select("store", nil, nil))
	group.Wait()
	same(t, len(r.Inspect()), 1)
}
