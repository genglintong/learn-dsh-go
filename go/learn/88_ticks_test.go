package learn

import (
	"slices"
	"testing"
)

func Test88WaitingQueue(t *testing.T) {
	for _, v := range []struct {
		in    []int
		close int
		want  []int
	}{
		{[]int{32, 32}, 55, []int{40, 50}}, {[]int{32, 32}, 45, []int{40, -1}},
		{[]int{1, 28, 29}, 49, []int{10, 30, 40}}, {[]int{12}, 18, []int{-1}},
		{[]int{2, 3, 4}, 31, []int{10, 20, 30}}, {nil, 10, nil},
	} {
		got := DistributeTicks(v.in, 10, v.close)
		if !slices.Equal(got, v.want) {
			t.Errorf("等待者 %v 在 %d 关闭，应该 %v，得到 %v", v.in, v.close, v.want, got)
		}
	}
}
