package learn

import "testing"

func Test447ListDeskRows(t *testing.T) {
	rows := []DeskRow{{"timer", "clock", "local", false, false}, {"front", "file", "local", false, true}, {"back", "file", "local", true, true}}
	for i, state := range []string{"schema", "inactive"} {
		out, total := ListDeskRows(rows, "file", i, 1)
		if total != 2 || len(out) != 1 || out[0].State != state || out[0].ID != "include:"+rows[i+1].ID {
			t.Fatalf("页 %d 共 %d 项 %v", i, total, out)
		}
	}
	if page, count := ListDeskRows(rows, "file", 9, 1); len(page) != 0 || count != 2 {
		t.Fatal("末页总数错误")
	}
}
