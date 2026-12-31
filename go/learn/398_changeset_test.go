package learn

import (
	"slices"
	"testing"
)

func Test398TracePrice(t *testing.T) {
	got, changed := TracePrice(7, []int{9}, []int{9}, []int{12})
	if got != 12 || !slices.Equal(changed, []int{1, 3}) {
		t.Error("等值写入不计入来源")
	}
	got, changed = TracePrice(7, []int{12, 7}, nil)
	if got != 7 || len(changed) != 0 {
		t.Error("同一层改完又撤销")
	}
	got, changed = TracePrice(7, []int{12}, []int{7})
	if got != 7 || !slices.Equal(changed, []int{1, 2}) {
		t.Error("两层依次改回原价，都留下可观察变化")
	}
}
