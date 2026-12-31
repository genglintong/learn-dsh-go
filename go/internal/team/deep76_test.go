package team

import "testing"

func TestDeep76CheckBeforeChange(t *testing.T) {
	b := New("desk", 2)
	b.Replay("team/task", stored("task-1", 1))
	apply := func(actor string, rev int, action string) string {
		next, issue := b.update(Actor{actor, actor}, map[string]any{"task_id": "task-1", "expected_revision": float64(rev), "action": action}, nil)
		if issue != nil {
			return issue.Code
		}
		if next.Revision != int64(rev+1) {
			t.Fatal("新版本必须正好加一")
		}
		b.accept(next)
		return "OK"
	}
	for _, c := range []struct {
		who          string
		rev          int
		action, want string
	}{
		{"price", 1, "claim", "OK"}, {"stock", 1, "claim", "TEAM_TASK_STALE_REVISION"}, {"stock", 2, "claim", "TEAM_TASK_ALREADY_CLAIMED"},
		{"stock", 2, "complete", "TEAM_TASK_UNAUTHORIZED"}, {"price", 2, "reassign", "TEAM_LEAD_REQUIRED"},
		{"desk", 2, "complete", "OK"}, {"price", 3, "reopen", "OK"},
	} {
		got := apply(c.who, c.rev, c.action)
		t.Logf("%s %s(v%d) → %s", c.who, c.action, c.rev, got)
		if got != c.want {
			t.Errorf("期望 %s", c.want)
		}
	}
	if task := b.tasks[0]; task.Revision != 4 || task.OwnerID != "" || task.Status != Pending {
		t.Fatal("重新打开后要允许其他成员接手")
	}
}
