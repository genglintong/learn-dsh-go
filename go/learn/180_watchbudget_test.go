package learn

import (
	"testing"
)

func Test180Budget(t *testing.T) {
	for _, c := range [][4]int{{15, 0, 4, 15}, {15, 9, 4, 6}, {15, 11, 4, 4}, {15, 15, 4, 4}} {
		if got := UnreadFloor(c[0], c[1], c[2]); got != c[3] {
			t.Fatal(c, got)
		}
	}
}
