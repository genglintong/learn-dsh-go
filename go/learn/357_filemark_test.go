package learn

import (
	"testing"
)

func Test357Identity(t *testing.T) {
	for _, c := range []struct {
		old, now string
		known    bool
		modified int
		stale    bool
	}{
		{"x", "x", true, 5000, false}, {"x", "y", true, 500, true}, {"", "", true, 0, true}, {"", "x", true, 1, true},
		{"", "x", false, 2999, false}, {"", "x", false, 3000, true}, {"", "x", false, 7000, true},
	} {
		if ModuleStale(c.old, c.now, c.known, c.modified, 5000) != c.stale {
			t.Errorf("%+v", c)
		}
	}
}
