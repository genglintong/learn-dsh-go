package learn

import (
	"testing"
)

func Test189Policy(t *testing.T) {
	for _, c := range []struct {
		outer, row, backup bool
		want               string
	}{
		{false, false, true, "skip"}, {false, true, false, "skip"}, {true, true, true, "use"}, {true, false, true, "backup"}, {true, false, false, "stop"},
	} {
		if got := RecordFate(c.outer, c.row, c.backup); got != c.want {
			t.Fatal(c, got)
		}
	}
}
