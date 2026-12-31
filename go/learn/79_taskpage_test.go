package learn

import (
	"slices"
	"testing"
)

func Test79ReadyPage(t *testing.T) {
	rows := []Ticket{{State: "completed"}, {State: "pending"}, {State: "pending", Blocked: true}, {State: "pending"}, {State: "deleted"}, {State: "pending"}}
	for _, c := range []struct {
		offset, limit int
		ids           []int
		next          int
	}{
		{0, 2, []int{2, 4}, 2}, {2, 2, []int{6}, 0}, {3, 1, nil, 0}, {0, 3, []int{2, 4, 6}, 0}, {1, 1, []int{4}, 2}, {9, 1, nil, 0},
	} {
		ids, next := ReadyPage(rows, c.offset, c.limit)
		t.Logf("跳过 %d 个符合条件的任务，显示 %v，下页 %d", c.offset, ids, next)
		if next != c.next || !slices.Equal(ids, c.ids) {
			t.Errorf("期望 %v，下页 %d", c.ids, c.next)
		}
	}
}
