package learn

import (
	"testing"
)

func Test120Ownership(t *testing.T) {
	live := Observation{"alpha", "", 10, 0}
	same := live
	other := live
	other.Parent = "beta"
	for _, c := range []struct {
		l, d      *Observation
		source    string
		persisted bool
	}{
		{&live, &same, "live", true}, {&live, &other, "conflict", false}, {&live, nil, "live", false}, {nil, &same, "disk", true}, {nil, nil, "missing", false}} {
		s, p := PreferObservation(c.l, c.d)
		if s != c.source || p != c.persisted {
			t.Errorf("want %s %t, got %s %t", c.source, c.persisted, s, p)
		}
	}
}
