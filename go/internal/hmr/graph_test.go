package hmr

import (
	"path/filepath"
	"testing"
)

func TestHMRImporters(t *testing.T) {
	root := t.TempDir()
	a, b, c := filepath.Join(root, "base.mjs"), "b", "c"
	name := filepath.Join(root, "package.json")
	write(t, name, "{}", 8000)
	modules := Modules{Importers: Graph{a: {b, c}, b: {c}, c: {b}}, Running: []Fiber{{"row", b, "", true}, {"leaf", c, "row", false}}, Roots: []string{root}}
	r := modules.PlanReplacement([]string{a, b})
	same(t, len(r.Pending), 0)
	same(t, r.Evicted, []string{a, b, c})
	same(t, r.Fibers, []string{"row", "leaf"})
	same(t, r.Plugins, []string{b, c})
	same(t, r.Manifests, []string{name})
}
func TestHMRForeign(t *testing.T) {
	modules := Modules{Importers: Graph{"changed": {"host"}, "other": {"outer"}}, Host: Set{"host": true}, Running: []Fiber{{"live", "host", "", false}, {"custom", "outer", "", false}}}
	r := modules.PlanReplacement([]string{"changed", "other", "free"})
	same(t, r.Pending, []Pending{{"changed", "host-module"}, {"other", "unmanaged-plugin"}})
	same(t, r.Evicted, []string{"free"})
	same(t, len(r.Fibers), 0)
}
func TestHMRCircular(t *testing.T) {
	a, d := AnalyzeChanges([]string{"a"}, []string{"host"}, Graph{"a": {"b", "d", "w", "host", "node:fs", "/node_modules/d"}, "b": {"c"}, "c": {"b", "a"}, "d": {"e"}, "e": {"d"}, "w": {"host"}})
	same(t, a, Set{"a": true, "b": true, "c": true})
	same(t, d, Set{"host": true, "w": true, "d": true, "e": true})
}
func TestHMROwnership(t *testing.T) {
	modules := Modules{Running: []Fiber{{"owner", "unrelated", "", true}, {"child", "leaf", "owner", false}}}
	r := modules.PlanReplacement([]string{"leaf"})
	same(t, r.Pending, []Pending{{"leaf", "unmanaged-plugin"}})
	same(t, len(r.Fibers), 0)
	if HasOwner("loop", map[string]Fiber{"loop": {ID: "loop", Parent: "loop"}}, Set{}) {
		t.Fatal("no live owner")
	}
}
