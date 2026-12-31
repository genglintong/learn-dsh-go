package learn

import "testing"

func Test70Advance(t *testing.T) {
	var clock TodoClock
	for _, step := range []struct {
		kind string
		want TodoClock
	}{
		{"write-open", TodoClock{true, true, 0}}, {"tool/result", TodoClock{true, true, 0}},
		{"assistant/message", TodoClock{true, true, 1}}, {"turn/start", TodoClock{false, true, 1}},
		{"user/message", TodoClock{false, true, 1}}, {"assistant/message", TodoClock{false, true, 2}},
		{"todo-reminder", TodoClock{false, true, 0}}, {"assistant/message", TodoClock{false, true, 1}},
		{"write-open", TodoClock{true, true, 0}}, {"write-done", TodoClock{true, false, 0}},
		{"assistant/message", TodoClock{true, false, 0}}, {"turn/start", TodoClock{}},
	} {
		clock = clock.Advance(step.kind)
		t.Logf("%s → %+v", step.kind, clock)
		if clock != step.want {
			t.Errorf("want %+v", step.want)
		}
	}
}
