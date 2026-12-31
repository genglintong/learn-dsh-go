package learn

import "testing"

func Test68FinishPage(t *testing.T) {
	for _, tc := range []struct {
		accepted, cut, ok bool
		want              string
		writes            int
	}{
		{false, true, true, "blocked", 0}, {true, false, true, "p1", 0}, {true, true, false, "p1\nnarrow search", 1},
		{true, true, true, "p1\nread saved.txt", 1},
	} {
		attempts := 0
		r := SearchReceipt{tc.accepted, "p1", "p1\np2", tc.cut}
		got := FinishPage(r, func(content string) (string, bool) {
			attempts++
			if content != r.Complete {
				t.Error("应该保存所有命中")
			}
			return "saved.txt", tc.ok
		})
		t.Logf("已接受=%v 截断=%v 能写=%v → %q", tc.accepted, tc.cut, tc.ok, got)
		if got != tc.want || attempts != tc.writes {
			t.Errorf("want %+v", tc)
		}
	}
}
