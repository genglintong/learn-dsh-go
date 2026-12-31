package hmr

import (
	"testing"
)

func TestDeep364MixedPlan(t *testing.T) {
	m := Modules{
		Importers: Graph{"a": {"price"}, "b": {"foreign"}, "c": {"main", "foreign"}, "d": {"price"}},
		Running:   []Fiber{{ID: "one", Module: "price", Managed: true}, {ID: "two", Module: "price", Managed: true}, {ID: "outside", Module: "foreign"}},
		Host:      Set{"main": true},
	}
	r := m.PlanReplacement([]string{"c", "b", "a", "d"})
	same(t, r.Pending, []Pending{{"c", "host-module"}, {"b", "unmanaged-plugin"}})
	same(t, r.Plugins, []string{"price"})
	same(t, r.Fibers, []string{"one", "two"})
	same(t, r.Evicted, []string{"a", "price", "d"})
}
