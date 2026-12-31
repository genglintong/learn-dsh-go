package learn

import (
	"testing"
)

func Test351Pages(t *testing.T) {
	check := func(offset, limit int, want [3]int) {
		a, b, n, ok := InventoryCut(5, offset, limit)
		if !ok || [3]int{a, b, n} != want {
			t.Fatal(offset, limit, want)
		}
	}
	check(0, 2, [3]int{0, 2, 2})
	check(4, 2, [3]int{4, 5, -1})
	check(99, 1, [3]int{5, 5, -1})
	for _, p := range [][2]int{{-1, 10}, {0, 0}, {0, 101}} {
		if _, _, _, ok := InventoryCut(5, p[0], p[1]); ok {
			t.Fatal("拒绝无效分页", p)
		}
	}
}
