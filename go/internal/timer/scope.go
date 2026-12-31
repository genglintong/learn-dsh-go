// Package timer ties timers, waiters and rate limits to an owner.
// The zero Scope is ready to use. Stop functions are idempotent.
package timer

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"
)

var ErrDisposed = errors.New("Context has been disposed")

type registration struct{ cancel func() }
type Scope struct {
	mu      sync.Mutex
	closed  bool
	entries map[*registration]struct{}
}

// Taking a one-shot and closing the owner compete for this same entry.
// A callback that was already taken is allowed to finish outside the lock.
func (s *Scope) take(e *registration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.entries[e]; !ok {
		return false
	}
	delete(s.entries, e)
	return true
}
func (s *Scope) active(e *registration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.entries[e]
	return ok
}
func (s *Scope) schedule(d time.Duration, repeat bool, run, abort func()) func() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		if abort != nil {
			abort()
		}
		return func() {}
	}
	if d <= 0 {
		d = time.Millisecond
	}
	e := &registration{}
	if s.entries == nil {
		s.entries = map[*registration]struct{}{}
	}
	s.entries[e] = struct{}{}
	if repeat {
		clock := time.NewTicker(d)
		stopped := make(chan struct{})
		e.cancel = func() {
			clock.Stop()
			close(stopped)
			if abort != nil {
				abort()
			}
		}
		go func() {
			for {
				select {
				case <-stopped:
					return
				case <-clock.C:
					if !s.active(e) {
						return
					}
					run()
				}
			}
		}()
	} else {
		clock := time.AfterFunc(d, func() {
			if s.take(e) {
				run()
			}
		})
		e.cancel = func() {
			clock.Stop()
			if abort != nil {
				abort()
			}
		}
	}
	s.mu.Unlock()
	return func() {
		if s.take(e) {
			e.cancel()
		}
	}
}

func (s *Scope) Timeout(d time.Duration, fn func()) func()  { return s.schedule(d, false, fn, nil) }
func (s *Scope) Interval(d time.Duration, fn func()) func() { return s.schedule(d, true, fn, nil) }
func (s *Scope) Wait(ctx context.Context, d time.Duration) error {
	result := make(chan error, 1)
	stop := s.schedule(d, false, func() { result <- nil }, func() { result <- ErrDisposed })
	defer stop()
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}
func (s *Scope) Close() {
	s.mu.Lock()
	s.closed = true
	pending := s.entries
	s.entries = nil
	s.mu.Unlock()
	for e := range pending {
		e.cancel()
	}
}

type Stream struct {
	mu    sync.Mutex
	queue []chan error
	end   error
	stop  func()
}

func (s *Scope) Ticks(d time.Duration) *Stream {
	q := &Stream{}
	q.stop = s.schedule(d, true, q.tick, func() { q.finish(ErrDisposed) })
	return q
}

// Each call registers one reader. Idle intervals do not create a backlog.
func (q *Stream) Next() <-chan error {
	q.mu.Lock()
	defer q.mu.Unlock()
	c := make(chan error, 1)
	if q.end != nil {
		c <- q.end
		close(c)
	} else {
		q.queue = append(q.queue, c)
	}
	return c
}
func (q *Stream) tick() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.queue) == 0 {
		return
	}
	c := q.queue[0]
	q.queue[0] = nil
	q.queue = q.queue[1:]
	c <- nil
	close(c)
}
func (q *Stream) finish(err error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.end != nil {
		return
	}
	q.end = err
	for _, c := range q.queue {
		c <- err
		close(c)
	}
	q.queue = nil
}
func (q *Stream) End(err error) {
	if err == nil {
		err = io.EOF
	}
	q.finish(err)
	q.stop()
}
