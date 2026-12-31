package learn

import (
	"slices"
	"testing"
)

func Test436DeskPage(t *testing.T) {
	rows := []CounterRow{{20, "c", false, false}, {50, "live", true, false}, {60, "child", false, true}, {20, "a", false, false}, {20, "b", false, false}, {19, "d", false, false}}
	ids, key := DeskPage(rows, nil, 2)
	if !slices.Equal(ids, []string{"a", "b"}) || key == nil || key.ID != "b" || rows[0].ID != "c" {
		t.Fatalf("首页 %v 游标 %v", ids, key)
	}
	rows = append(rows, CounterRow{Created: 70, ID: "new"})
	ids, key = DeskPage(rows, key, 2)
	if !slices.Equal(ids, []string{"c", "d"}) || key != nil {
		t.Fatalf("末页 %v 游标 %v", ids, key)
	}
}
