package learn

import (
	"testing"
)

func Test127Reconcile(t *testing.T) {
	for _, c := range []struct {
		live, disk, old, changed bool
		action                   string
		drop                     bool
	}{
		{true, true, true, true, "resident", false}, {true, false, true, false, "resident", true}, {false, false, true, false, "none", true},
		{false, true, false, false, "insert", false}, {false, true, true, true, "insert", true}, {false, true, true, false, "reuse", false}} {
		a, drop := IndexLocation(c.live, c.disk, c.old, c.changed)
		if a != c.action || drop != c.drop {
			t.Errorf("%+v got %s %t", c, a, drop)
		}
	}
}
