package learn

import (
	"slices"
	"testing"
)

func Test339Slots(t *testing.T) {
	v, left := DetailSlots(4, 2, []LookupResult{{1, "B"}, {-1, "bad"}, {2, "C"}, {0, "A"}})
	if !slices.Equal(v, []string{"A", "B"}) || left != 2 {
		t.Fatal("结果按输入位置，遗漏数按查询范围")
	}
	v, left = DetailSlots(2, 9, []LookupResult{{1, "B"}})
	if !slices.Equal(v, []string{"", "B"}) || left != 0 {
		t.Fatal("缺少的槽位不能重排")
	}
}
