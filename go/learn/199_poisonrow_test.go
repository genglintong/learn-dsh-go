package learn

import (
	"testing"
)

func Test199Rebuild(t *testing.T) {
	old := BasketView{"old", 147}
	for _, ok := range [][2]bool{{false, true}, {true, false}, {false, false}, {true, true}} {
		got := RepairPair(old, ok[0], ok[1], "basket", []int{7, 1})
		want := BasketView{"basket", 8}
		if ok[0] && ok[1] {
			want = old
		}
		if got != want {
			t.Fatal("不能混入可疑的旧值", ok, got)
		}
	}
}
