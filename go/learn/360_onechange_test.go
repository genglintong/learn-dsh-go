package learn

import (
	"testing"
)

func Test360Merge(t *testing.T) {
	check := func(n int, events ...string) {
		t.Helper()
		if got := DirtyPasses(events); got != n {
			t.Error(events, got, n)
		}
	}
	check(0, "done")
	check(1, "change", "change", "change")
	check(2, "change", "change", "change", "done", "done")
	check(3, "change", "done", "change", "change", "done")
	check(1, "change", "change", "close", "done", "change")
}
