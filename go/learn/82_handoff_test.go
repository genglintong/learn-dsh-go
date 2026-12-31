package learn

import "testing"

func Test82SameProcess(t *testing.T) {
	for _, v := range []struct {
		why            string
		live, tracked  bool
		action, handle string
	}{
		{"timeout", true, true, "detach", "p7"}, {"timeout", true, false, "kill", ""},
		{"cancel", true, true, "cancel", ""}, {"timeout", false, true, "collect", ""}, {"exit", false, false, "collect", ""},
	} {
		action, id := CommandEnd("p7", v.why, v.live, v.tracked)
		if action != v.action || id != v.handle {
			t.Errorf("事件 %s，运行中 %t，预登记 %t，期望 %s %q，得到 %s %q", v.why, v.live, v.tracked, v.action, v.handle, action, id)
		}
	}
	if a, _ := CommandEnd("", "timeout", true, true); a == "detach" {
		t.Error("不能移交空编号")
	}
}
