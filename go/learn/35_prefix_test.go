package learn

import (
	"slices"
	"testing"
)

func Test35Cuts(t *testing.T) {
	both := []string{"a", "b"}
	for _, tc := range []struct {
		start bool
		n     int
		want  TailRepair
	}{
		{false, 0, TailRepair{Requeue: both}},
		{true, 0, TailRepair{Unrecorded: both}},
		{true, 1, TailRepair{History: both[:1], Unrecorded: both[1:]}},
		{true, 2, TailRepair{History: both}},
	} {
		got, err := InspectCut(both, tc.start, both[:tc.n])
		if err != nil || !slices.Equal(tc.want.History, got.History) || !slices.Equal(tc.want.Unrecorded, got.Unrecorded) || !slices.Equal(tc.want.Requeue, got.Requeue) {
			t.Errorf("步骤已开始 %v，已记 %d 条，得到 %+v, %v", tc.start, tc.n, got, err)
		}
	}
}

func Test35RejectWrongOrder(t *testing.T) {
	for _, ids := range [][]string{{"b"}, {"a", "a"}, {"a", "b", "extra"}} {
		if _, err := InspectCut([]string{"a", "b"}, true, ids); err == nil {
			t.Errorf("错误的输入次序 %v", ids)
		}
	}
	if _, err := InspectCut([]string{"a"}, false, []string{"a"}); err == nil {
		t.Error("还没有 step/start，不应已经写下输入")
	}
}
