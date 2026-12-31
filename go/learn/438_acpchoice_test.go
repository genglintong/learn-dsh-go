package learn

import "testing"

func Test438PickDeskModel(t *testing.T) {
	old := DeskModel{"api", "flash", "low"}
	rows := []string{"pro", "reserved"}
	for _, tc := range []struct {
		in   string
		ok   bool
		want DeskModel
	}{
		{`["api","pro"]`, true, DeskModel{"api", "pro", ""}},
		{`["api","flash"]`, true, DeskModel{"api", "flash", ""}},
		{`["account","pro"]`, false, old}, {"pro", false, old},
	} {
		got, ok := PickDeskModel(old, rows[:1], tc.in)
		if ok != tc.ok || got != tc.want || rows[1] != "reserved" {
			t.Fatalf("值 %s 选择 %v 目录 %v", tc.in, got, rows)
		}
	}
}
