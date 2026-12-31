package ptc

import (
	"math"
	"testing"
)

func TestDeep157Allowance(t *testing.T) {
	c := Default()
	c.PerMinute = 5
	c.MaxTimeoutMS = 120000
	for _, tc := range []struct {
		ms   float64
		want int
	}{{30000, 2}, {11999.9, 0}, {12000, 1}, {120000, 10}, {900000, 10}, {-1, 0}, {math.NaN(), 0}} {
		if got := allowance(c, tc.ms); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}
