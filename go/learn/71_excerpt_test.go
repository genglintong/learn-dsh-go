package learn

import "testing"

func Test71AroundOpen(t *testing.T) {
	costs := []int{1, 3, 4, 2, 5}
	for _, tc := range []struct{ room, first, lo, hi int }{
		{3, 2, 0, 0}, {4, 2, 2, 3}, {6, 2, 2, 4}, {7, 2, 1, 3}, {9, 2, 1, 4},
		{10, 2, 0, 4}, {14, 2, 1, 5}, {15, 2, 0, 5}, {4, 0, 0, 2}, {15, -1, 0, 0},
	} {
		lo, hi := AroundOpen(costs, tc.first, tc.room)
		t.Logf("首个未完成下标 %d 剩余 %d → [%d,%d)", tc.first, tc.room, lo, hi)
		if lo != tc.lo || hi != tc.hi {
			t.Errorf("want %d %d", tc.lo, tc.hi)
		}
	}
}
