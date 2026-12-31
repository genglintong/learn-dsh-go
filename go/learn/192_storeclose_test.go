package learn

import (
	"testing"
)

func Test192Lifetime(t *testing.T) {
	for _, c := range []struct {
		in   []string
		want int
	}{
		{[]string{"ok", "close", "ok"}, 1},
		{[]string{"fail", "ok", "close", "close"}, 2},
		{[]string{"unknown", "ok", "close"}, 1},
		{[]string{"close", "ok"}, 0},
		{nil, 0},
	} {
		if got := DrainWrites(c.in); got != c.want {
			t.Fatal(c, got)
		}
	}
}
