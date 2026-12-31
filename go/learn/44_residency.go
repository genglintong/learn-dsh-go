package learn

import (
	"slices"
	"sync"
)

// The identity of a live worker is stronger than the reusable session ID.
type WorkerVisit struct {
	Session string
	mu      sync.Mutex
	closed  bool
	pending [][]string
}

func (visit *WorkerVisit) End() {
	visit.mu.Lock()
	defer visit.mu.Unlock()
	visit.closed = true
}

func (visit *WorkerVisit) Claim() [][]string {
	visit.mu.Lock()
	defer visit.mu.Unlock()
	result := visit.pending
	visit.pending = nil
	return result
}

// Capture the visit when the hook starts. Do not look up a new worker by
// session ID when its slow command finally returns.
func (visit *WorkerVisit) OnLifecycle(point string) func([]string) bool {
	return func(texts []string) bool {
		if point != "SubagentStart" || len(texts) == 0 {
			return false
		}
		visit.mu.Lock()
		defer visit.mu.Unlock()
		if visit.closed {
			return false
		}
		visit.pending = append(visit.pending, slices.Clone(texts))
		return true
	}
}
