package plugin

import (
	"context"
	"testing"
)

func TestDeep334Stop(t *testing.T) {
	removed := false
	q := demoManager(t, func(o *ProfileOptions) { o.Remove = func(context.Context, string) error { removed = true; return nil } })
	q.check(q.selectExtra(false), true, "")
	q.check(q.result(q.manager.RemoveBundle(t.Context(), "extra")), false, "stop-profile")
	q.check(q.result(q.manager.RemoveBundle(t.Context(), "core")), false, "not-removable")
	same(t, removed, false)
}
