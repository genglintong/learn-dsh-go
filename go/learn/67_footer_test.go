package learn

import (
	"strings"
	"testing"
)

func Test67PlanNotice(t *testing.T) {
	long := strings.Repeat("abcd", 100)
	for _, tc := range []struct {
		tool          string
		cap           int
		ok            bool
		action        string
		calls, budget int
	}{
		{"read", 1, true, "inline", 0, 0}, {"grep", 104, true, "inline", 0, 0}, {"grep", 36, false, "inline", 1, 0},
		{"grep", 4, true, "inline", 1, 0}, {"grep", 6, true, "notice", 1, 0}, {"grep", 22, true, "notice", 1, 0}, {"grep", 23, true, "ends", 1, 9}, {"grep", 36, true, "ends", 1, 22},
	} {
		calls := 0
		got := PlanNotice(tc.tool, long, tc.cap, func() (string, bool) { calls++; return "12345678", tc.ok })
		t.Logf("工具 %s 上限 %d 成功 %v → %+v 请求保存 %d 次", tc.tool, tc.cap, tc.ok, got, calls)
		if got.Action != tc.action || got.BodyBudget != tc.budget || calls != tc.calls {
			t.Errorf("want %+v", tc)
		}
	}
}
