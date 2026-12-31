package jobs

import (
	"slices"
	"sync/atomic"
)

// An owner sees its own jobs and unowned work. A composition may subscribe
// to a declared scope instead. Broad access is explicit.
type Filter struct {
	Owner, Scope string
	All          bool
}

func (f Filter) matches(o Owner) bool {
	if f.All {
		return true
	}
	if f.Scope != "" {
		return slices.Contains(o.Scopes, f.Scope)
	}
	return o.ID == "" || o.ID == f.Owner
}

type JobEvent struct {
	Type             string
	Job              JobView
	ID, Owner, Cause string
	Total            int64
	Awaited          bool
}
type subscription struct {
	filter   Filter
	listener func(JobEvent)
	closed   atomic.Bool
}
type delivery struct {
	event   JobEvent
	targets []*subscription
}
type observerHub struct {
	subs       []*subscription
	pending    []delivery
	delivering bool
}

func (r *Registry) Subscribe(filter Filter, listener func(JobEvent)) func() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if listener == nil || r.closed {
		return func() {}
	}
	sub := &subscription{filter: filter, listener: listener}
	r.hub.subs = append(r.hub.subs, sub)
	return func() {
		if sub.closed.Swap(true) {
			return
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		r.hub.subs = slices.DeleteFunc(r.hub.subs, func(v *subscription) bool { return v == sub })
	}
}

func (r *Registry) publish(j *job, kind string) {
	if !j.tracked || len(r.hub.subs) == 0 {
		return
	}
	var targets []*subscription
	for _, sub := range r.hub.subs {
		if !sub.closed.Load() && sub.filter.matches(j.owner) {
			targets = append(targets, sub)
		}
	}
	if len(targets) == 0 {
		return
	}
	e := JobEvent{Type: kind}
	if kind == "output" {
		e.ID, e.Owner, e.Total = j.id, j.owner.ID, j.ring.total
	} else {
		e.Job = j.view()
		if kind == "settled" {
			e.Awaited = j.waiters > 0
			e.Cause = j.cause
		}
	}
	r.hub.pending = append(r.hub.pending, delivery{e, targets})
}

func (s *subscription) notify(e JobEvent) {
	if s.closed.Load() {
		return
	}
	// A failing viewer must not prevent the other observers or the job
	// from completing. Events contain no shared mutable job state.
	defer func() { _ = recover() }()
	s.listener(e)
}

// Deliver outside the jobs mutex. A re-entrant call can read the committed
// state, unsubscribe, or enqueue a later event without interleaving callbacks.
func (r *Registry) flush() {
	h := &r.hub
	if h.delivering || len(h.pending) == 0 {
		r.mu.Unlock()
		return
	}
	h.delivering = true
	for len(h.pending) > 0 {
		item := h.pending[0]
		h.pending[0] = delivery{}
		h.pending = h.pending[1:]
		r.mu.Unlock()
		for _, s := range item.targets {
			s.notify(item.event)
		}
		r.mu.Lock()
	}
	h.delivering = false
	r.mu.Unlock()
}
