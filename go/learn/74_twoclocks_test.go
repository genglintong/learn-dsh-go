package learn

import (
	"slices"
	"testing"
)

func Test74NextInput(t *testing.T) {
	results := []string{"ok-1", "ok-2"}
	inbox := []string{"repeat-tool-reminder"}
	for _, tc := range []struct {
		clock             TodoClock
		allowed, accepted bool
		want              []string
	}{
		{TodoClock{false, true, 2}, true, true, []string{"ok-1", "ok-2", "repeat-tool-reminder", "todo-reminder"}},
		{TodoClock{true, true, 1}, true, true, []string{"ok-1", "ok-2", "repeat-tool-reminder"}},
		{TodoClock{true, false, 8}, true, true, []string{"ok-1", "ok-2", "repeat-tool-reminder"}},
		{TodoClock{true, true, 2}, false, true, []string{"ok-1", "ok-2", "repeat-tool-reminder"}},
		{TodoClock{true, true, 2}, true, false, nil},
	} {
		got := NextInput(results, inbox, tc.clock, 2, tc.allowed, tc.accepted)
		t.Logf("%+v 可调用=%t 准入=%t → %v", tc.clock, tc.allowed, tc.accepted, got)
		if !slices.Equal(got, tc.want) {
			t.Errorf("want %v", tc.want)
		}
	}
}
