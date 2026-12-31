package plugin

import (
	"errors"
	"testing"
)

func TestDeep333Receipt(t *testing.T) {
	q := demoManager(t)
	run := func(write bool) Change {
		return q.result(q.manager.transaction(t.Context(), Change{Stage: "profile"}, func(r *Change) error {
			if write {
				put(t, q.path, "- id: managed\n  disabled: true\n")
			}
			r.Stage = "reload"
			return errors.New("offline")
		}))
	}
	for _, write := range []bool{false, true, false} {
		r := run(write)
		q.check(r, write, "operation-error")
		same(t, r.Stage, "reload")
	}
}
