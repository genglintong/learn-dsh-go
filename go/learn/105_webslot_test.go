package learn

import (
	"slices"
	"testing"
)

func Test105Slots(t *testing.T) {
	initial := []int{0, 20}
	for _, tt := range []struct {
		now  int
		stop bool
		want []int
		wait int
	}{
		{80, false, []int{0, 20}, 921},
		{1000, false, []int{0, 20}, 1},
		{1001, false, []int{20, 1001}, 0},
		{1300, true, []int{0, 20}, -1},
		{1300, false, []int{1300}, 0},
	} {
		got, wait := RequestSlot(initial, tt.now, 2, tt.stop)
		if wait != tt.wait || !slices.Equal(got, tt.want) {
			t.Errorf("时刻 %d，起点 %v 等待 %d，希望 %v 和 %d", tt.now, got, wait, tt.want, tt.wait)
		}
	}
}
