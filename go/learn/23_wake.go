package learn

import (
	"context"
	"sync"
	"time"
)

// The caller has already committed each message to the journal.
// This mailbox stores just the IDs needed for a next-step claim.
type StepMailbox struct {
	mu      sync.Mutex
	pending []string
	ready   chan struct{}
}

func (b *StepMailbox) Post(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pending = append(b.pending, id)
	if b.ready != nil {
		close(b.ready)
		b.ready = nil
	}
}

// Wait observes availability. The agent loop owns Claim.
func (b *StepMailbox) Wait(ctx context.Context, timeout time.Duration) (timedOut bool, err error) {
	b.mu.Lock()
	if len(b.pending) > 0 {
		b.mu.Unlock()
		return false, nil
	}
	if b.ready == nil {
		b.ready = make(chan struct{})
	}
	ready := b.ready
	b.mu.Unlock()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ready:
		return false, nil
	case <-ctx.Done():
		return false, ctx.Err()
	case <-timer.C:
		return true, nil
	}
}

func (b *StepMailbox) Claim() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	ids := b.pending
	b.pending = nil
	return ids
}
