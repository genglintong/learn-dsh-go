package timer

import (
	"sync"
	"time"
)

// Trigger retains the latest argument in a burst. A generation number
// invalidates a callback already taken by the timer but still waiting
// for this trigger's lock.
type Trigger[T any] struct {
	owner                         *Scope
	mu                            sync.Mutex
	delay                         time.Duration
	last                          time.Time
	generation                    uint64
	debounce, noTrailing, stopped bool
	send                          func(T)
	cancel                        func()
}

func Debounce[T any](owner *Scope, d time.Duration, fn func(T)) *Trigger[T] {
	return &Trigger[T]{owner: owner, delay: d, debounce: true, send: fn}
}
func Throttle[T any](owner *Scope, d time.Duration, noTrailing bool, fn func(T)) *Trigger[T] {
	return &Trigger[T]{owner: owner, delay: d, noTrailing: noTrailing, send: fn}
}
func (s *Scope) closedNow() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.closed }
func (t *Trigger[T]) Stop() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.stopped = true
	if t.cancel != nil {
		t.cancel()
		t.cancel = nil
	}
}
func (t *Trigger[T]) Send(value T) {
	t.mu.Lock()
	if t.stopped || t.owner.closedNow() {
		t.mu.Unlock()
		return
	}
	t.generation++
	if t.cancel != nil {
		t.cancel()
		t.cancel = nil
	}
	wait := t.delay
	if !t.debounce {
		now := time.Now()
		wait = t.delay - now.Sub(t.last)
		if t.last.IsZero() || wait <= 0 {
			t.last = now
			t.mu.Unlock()
			t.send(value)
			return
		}
		if t.noTrailing {
			t.mu.Unlock()
			return
		}
	}
	generation := t.generation
	t.cancel = t.owner.Timeout(wait, func() {
		t.mu.Lock()
		if t.stopped || generation != t.generation || t.owner.closedNow() {
			t.mu.Unlock()
			return
		}
		t.last = time.Now()
		t.cancel = nil
		t.mu.Unlock()
		t.send(value)
	})
	t.mu.Unlock()
}
