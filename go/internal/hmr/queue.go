package hmr

import (
	"context"
	"errors"
	"sync"
)

var ErrNested = errors.New("HMR transactions cannot be nested")
var ErrClosed = errors.New("HMR is disposed")

type queueKey struct{ queue *Queue }

// Queue gives each operation the previous operation's completion signal.
// A failure never poisons later operations. Use the callback context for
// nested work, including shutdown from a configuration change.
type Queue struct {
	mu      sync.Mutex
	last    chan struct{}
	closing bool
}

func (q *Queue) Inside(ctx context.Context) bool { return ctx.Value(queueKey{q}) != nil }

func (q *Queue) RunExclusive(ctx context.Context, action func(context.Context) error) error {
	if q.Inside(ctx) {
		return ErrNested
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	q.mu.Lock()
	if q.closing {
		q.mu.Unlock()
		return ErrClosed
	}
	previous := q.last
	done := make(chan struct{})
	q.last = done
	q.mu.Unlock()
	if previous != nil {
		select {
		case <-previous:
		case <-ctx.Done():
			// Pass the baton only after the earlier owner is done.
			go func() { <-previous; close(done) }()
			return ctx.Err()
		}
	}
	defer close(done)
	q.mu.Lock()
	closed := q.closing
	q.mu.Unlock()
	if closed {
		return ErrClosed
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	return action(context.WithValue(ctx, queueKey{q}, true))
}
func (q *Queue) Close(ctx context.Context) error {
	q.mu.Lock()
	q.closing = true
	last := q.last
	q.mu.Unlock()
	if last == nil || q.Inside(ctx) {
		return nil
	}
	select {
	case <-last:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
