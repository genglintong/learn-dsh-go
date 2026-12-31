package jobs

import (
	"testing"
)

func TestDeep182Dispose(t *testing.T) {
	r := New(Default())
	defer r.Close()
	j := &job{tracked: true, owner: Owner{ID: "A"}}
	send := func() { r.mu.Lock(); r.publish(j, "progress"); r.flush() }
	n := 0
	var off func()
	off = r.Subscribe(Filter{All: true}, func(JobEvent) { n++; off() })
	keep := r.Subscribe(Filter{All: true}, func(JobEvent) { n++ })
	send()
	off()
	send()
	keep()
	keep()
	send()
	if n != 3 {
		t.Fatal("expected both, then just one, then neither", n)
	}
}
