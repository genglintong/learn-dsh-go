package learn

import (
	"testing"
)

func Test198Suffix(t *testing.T) {
	if n, ok := Reprice(7, 1, 1, []int{7, 1, 0}); !ok || n != 8 {
		t.Fatal("重复读不等于重复加")
	}
	if _, ok := Reprice(7, 1, 3, []int{0}); ok {
		t.Fatal("漏了第二次改价")
	}
	if n, ok := Reprice(99, 9, 0, []int{0, 7, 1, 0}); !ok || n != 8 {
		t.Fatal("缓存超前要重算")
	}
	if n, ok := Reprice(8, 3, 4, nil); !ok || n != 8 {
		t.Fatal("恰好没有新事件")
	}
}
