package learn

import (
	"testing"
)

func Test111LogPrefix(t *testing.T) {
	sizes := []int{4, 5, 6}
	for limit, want := range map[int]int{24: 0, 25: 1, 31: 1, 32: 2, 38: 2, 39: 3} {
		if got := LogPrefix(9, 20, limit, sizes); got != want {
			t.Fatalf("上限 %d，期望 %d 条，得到 %d", limit, want, got)
		}
	}
	if LogPrefix(9, 20, 26, []int{7, 1}) != 0 {
		t.Fatal("不能跳过大事件")
	}
	if LogPrefix(9, 20, 10, nil) != 0 {
		t.Fatal("没有事件")
	}
}
