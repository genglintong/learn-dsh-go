package commands

import (
	"testing"
)

func TestDeep138Resolve(t *testing.T) {
	r := New(map[string]bool{"goal": true, "plan": true})
	def := Definition{Descriptor: Descriptor{Name: "goal", Description: "fixture"}, Action: "local"}
	dispose, err := r.Register("case", def)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Register("case", def); err == nil {
		t.Fatal("duplicate")
	}
	if d, ok := resolve(r.view("case"), "goal"); !ok || d.Action != "local" {
		t.Fatal(d, ok)
	}
	if _, ok := resolve(r.view("case"), "目标"); ok {
		t.Fatal("hidden alias")
	}
	if d, ok := resolve(r.view("other"), "目标"); !ok || d.Action != "goal" {
		t.Fatal(d, ok)
	}
	dispose()
	if d, ok := resolve(r.view("case"), "目标"); !ok || d.Name != "goal" {
		t.Fatal(d, ok)
	}
	replacement, err := r.Register("case", def)
	if err != nil {
		t.Fatal(err)
	}
	dispose()
	if d, ok := r.Raw("case", "/goal"); !ok || d.Action != "local" {
		t.Fatal("old disposer removed new definition")
	}
	replacement()
	def = r.view("other")["goal"]
	alias := new(Registry)
	for _, name := range []string{"unit", "aim"} {
		def.Name = name
		if _, err := alias.Register("", def); err != nil {
			t.Fatal(err)
		}
	}
	def.Input.Hint = "changed"
	d, ok := resolve(alias.view(""), "goal")
	if !ok || d.Name != "aim" || d.Input.Hint == "changed" {
		t.Fatal(d, ok)
	}
}
