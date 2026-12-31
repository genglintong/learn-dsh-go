package learn

import "testing"

func Test76ClaimTicket(t *testing.T) {
	pending := Ticket{Revision: 1, State: "pending"}
	first, code := ClaimTicket(pending, 1, "price")
	if code != "OK" || first.Owner != "price" || first.Revision != 2 || first.State != "in_progress" {
		t.Fatal(first, code)
	}
	for _, tc := range []struct {
		before    Ticket
		revision  int
		who, want string
	}{
		{first, 1, "stock", "STALE"}, {first, 2, "stock", "OWNED"}, {first, 2, "price", "BLOCKED"},
		{Ticket{Revision: 2, State: "deleted"}, 1, "price", "STALE"},
		{Ticket{Revision: 2, State: "deleted"}, 2, "price", "DELETED"},
		{Ticket{Revision: 1, State: "pending", Blocked: true}, 1, "price", "BLOCKED"},
	} {
		after, reason := ClaimTicket(tc.before, tc.revision, tc.who)
		t.Logf("%s 持有 v%d，当前 v%d，得到 %s", tc.who, tc.revision, tc.before.Revision, reason)
		if reason != tc.want || after != tc.before {
			t.Errorf("拒绝后状态应保持不变，期望 %s，实际 %+v", tc.want, after)
		}
	}
}
