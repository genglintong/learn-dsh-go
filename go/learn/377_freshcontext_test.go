package learn

import (
	"testing"
)

func Test377Reminder(t *testing.T) {
	base := RunContext{"/cart", "read-only", "ask", "lead"}
	if NeedReminder(base, base) {
		t.Error("重复发出")
	}
	for _, now := range []RunContext{{"/a", "read-only", "ask", "lead"}, {"/cart", "workspace-write", "ask", "lead"}, {"/cart", "read-only", "never", "lead"}, {"/cart", "read-only", "ask", "worker"}} {
		if !NeedReminder(base, now) {
			t.Error(now)
		}
	}
}
