package learn

import (
	"slices"
	"testing"
)

func Test39Verdict(t *testing.T) {
	ask := HookVerdict{"ask", "ask a person", "audit"}
	block := HookVerdict{"block", "bad format", "lint"}
	deny := HookVerdict{"deny", "failed tests", "test"}
	allow := HookVerdict{"allow", "ignore", ""}
	for _, c := range []struct {
		in           []HookVerdict
		want, reason string
		hints        []string
	}{
		{nil, "pass", "", nil},
		{[]HookVerdict{ask, allow}, "ask", "ask a person", []string{"audit"}},
		{[]HookVerdict{ask, block, deny, allow}, "deny", "bad format\n\nfailed tests", []string{"audit", "lint", "test"}},
		{[]HookVerdict{deny, ask, block}, "deny", "failed tests\n\nbad format", []string{"test", "audit", "lint"}},
	} {
		got := MergeReviews(c.in)
		if got.Action != c.want || got.Reason != c.reason || !slices.Equal(got.Hints, c.hints) {
			t.Fatalf("输入 %+v，得到 %+v，期望 %s %q %v", c.in, got, c.want, c.reason, c.hints)
		}
	}
}
