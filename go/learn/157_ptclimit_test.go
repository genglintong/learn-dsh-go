package learn

import (
	"testing"
)

func Test157Limit(t *testing.T) {
	for _, tc := range [][4]int{{120000, 1, 0, 2}, {119999, 1, 0, 1}, {120000, 1, 2, 0}, {30000, 5, 1, 1}, {1000, 1, 4, 0}} {
		if got := CallAllowance(tc[0], tc[1], tc[2]); got != tc[3] {
			t.Fatal(tc, got)
		}
	}
}
