package learn

import (
	"slices"
	"testing"
)

func Test89ClosingTime(t *testing.T) {
	source := []UpdateAt{{0, "A"}, {3, "B"}, {6, "C"}}
	for _, v := range []struct {
		mode string
		end  int
		want []UpdateAt
	}{
		{"debounce", 20, []UpdateAt{{16, "C"}}}, {"both", 20, []UpdateAt{{0, "A"}, {10, "C"}}}, {"first", 20, []UpdateAt{{0, "A"}}},
		{"both", 8, []UpdateAt{{0, "A"}}}, {"debounce", 12, nil},
	} {
		got := DeliverBurst(source, v.mode, 10, v.end)
		if !slices.Equal(got, v.want) {
			t.Errorf("模式 %s 到 %d 关闭，期望 %v，得到 %v", v.mode, v.end, v.want, got)
		}
	}
	next := append(source, UpdateAt{12, "D"})
	if got := DeliverBurst(next, "both", 10, 23); !slices.Equal(got, []UpdateAt{{0, "A"}, {10, "C"}, {20, "D"}}) {
		t.Errorf("补发也更新上次发送时刻，得到 %v", got)
	}
}
