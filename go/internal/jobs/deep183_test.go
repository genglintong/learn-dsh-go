package jobs

import (
	"testing"
)

func TestDeep183Drop(t *testing.T) {
	r := New(Default())
	j := &job{id: "one", owner: Owner{ID: "A"}, status: "stopping", tracked: true, background: true}
	r.jobs[j.id] = j
	r.order = []string{j.id}
	r.trackedIDs = []string{j.id}
	count := 0
	defer r.Subscribe(Filter{Owner: "A"}, func(e JobEvent) {
		if e.Type == "removed" {
			count++
		}
	})()
	if r.Remove("B", j.id) != ErrForeign || r.Remove("A", j.id) != ErrActive {
		t.Fatal("premature")
	}
	j.status = "failed"
	if err := r.Remove("A", j.id); err != nil {
		t.Fatal(err)
	}
	if len(r.Snapshots("A")) != 0 || len(r.order) != 0 || r.Remove("A", j.id) != ErrMissing || count != 1 {
		t.Fatal("stale or duplicate")
	}
}
