package learn

import "testing"

func Test73Hit(t *testing.T) {
	var s Streak
	for _, step := range []struct {
		key                      string
		ignored, restart, failed bool
		next                     Streak
		note                     string
	}{
		{"read:a", false, false, false, Streak{"read:a", 1}, ""},
		{"todo", true, false, false, Streak{"read:a", 1}, ""},
		{"read:a", false, false, true, Streak{"read:a", 2}, "gentle"},
		{"wait", true, true, true, Streak{"read:a", 2}, ""},
		{"read:a", false, false, false, Streak{"read:a", 3}, "detail"},
		{"read:a", false, false, false, Streak{"read:a", 4}, ""},
		{"read:b", false, false, false, Streak{"read:b", 1}, ""},
		{"wait", true, true, false, Streak{}, ""},
		{"read:b", false, false, false, Streak{"read:b", 1}, ""},
	} {
		next, note := s.Hit(step.key, step.ignored, step.restart, step.failed)
		t.Logf("%+v 遇到 %s → %+v %s", s, step.key, next, note)
		if next != step.next || note != step.note {
			t.Errorf("want %+v %s", step.next, step.note)
		}
		s = next
	}
}
