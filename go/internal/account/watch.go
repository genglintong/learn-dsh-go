package account

import (
	"context"
	"errors"
	"iter"
)

type Update struct {
	Type  string `json:"type"`
	State State  `json:"state"`
}
type watcher struct {
	notify             chan struct{}
	identity, expiries bool
	pending            string
	count              int
}

// State refreshes coalesce. Expiry notifications are counted individually.
func (s *Service) changed(kind string) {
	for w := range s.watchers {
		if w.expiries != (kind == "session-expired") || kind == "identity" && !w.identity {
			continue
		}
		switch {
		case w.expiries:
			w.count++
		case kind == "credentials-changed":
			w.pending = kind
		case w.pending == "":
			w.pending = "snapshot"
		}
		select {
		case w.notify <- struct{}{}:
		default:
		}
	}
}
func (s *Service) observe(ctx context.Context, identity, expiries bool) iter.Seq2[Update, error] {
	return func(yield func(Update, error) bool) {
		w := &watcher{notify: make(chan struct{}, 1), identity: identity, expiries: expiries}
		if !expiries {
			w.pending = "snapshot"
		}
		s.mu.Lock()
		s.watchers[w] = struct{}{}
		s.mu.Unlock()
		defer func() { s.mu.Lock(); delete(s.watchers, w); s.mu.Unlock() }()
		for {
			s.mu.Lock()
			if s.closed || ctx.Err() != nil {
				s.mu.Unlock()
				return
			}
			if w.count != 0 {
				w.count--
				s.mu.Unlock()
				if !yield(Update{Type: "session-expired"}, nil) {
					return
				}
				continue
			}
			if w.pending != "" {
				kind := w.pending
				w.pending = ""
				state, e := s.stateLocked()
				s.mu.Unlock()
				if !yield(Update{kind, state}, e) || e != nil {
					return
				}
				continue
			}
			s.mu.Unlock()
			select {
			case <-w.notify:
			case <-ctx.Done():
				return
			case <-s.background.Done():
				return
			}
		}
	}
}
func (s *Service) Watch(ctx context.Context, identity bool) iter.Seq2[Update, error] {
	return s.observe(ctx, identity, false)
}
func (s *Service) WatchExpiry(ctx context.Context) iter.Seq[string] {
	return func(yield func(string) bool) {
		for update := range s.observe(ctx, false, true) {
			if !yield(update.Type) {
				return
			}
		}
	}
}

// ErrSignedOut identifies the upstream hook that preserves pending inbox mail.
var ErrSignedOut = errors.New("deepseek-account/signed-out")

type report struct {
	running func() bool
	cancel  context.CancelCauseFunc
}

// BindTask registers only a running turn on this route. A turn can be waiting
// on a tool with no open HTTP request when a different turn signs out.
func (p *Provider) BindTask(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(parent)
	item := &report{running: func() bool { return ctx.Err() == nil }, cancel: cancel}
	s := p.service
	s.mu.Lock()
	if s.closed || s.removing {
		cancel(ErrSignedOut)
	} else {
		s.reports[item] = struct{}{}
	}
	s.mu.Unlock()
	return ctx, func() {
		cancel(nil)
		s.mu.Lock()
		delete(s.reports, item)
		s.mu.Unlock()
	}
}

// Caller holds s.mu. Reports from external registries are read-only.
func (s *Service) endTasks() {
	for task := range s.reports {
		if task.cancel != nil {
			task.cancel(ErrSignedOut)
			delete(s.reports, task)
		}
	}
}

func (s *Service) RegisterRunningTaskReport(fn func() bool) func() {
	item := &report{running: fn}
	s.mu.Lock()
	if !s.closed && fn != nil {
		s.reports[item] = struct{}{}
	}
	s.mu.Unlock()
	return func() { s.mu.Lock(); delete(s.reports, item); s.mu.Unlock() }
}
func (s *Service) HasRunningAccountTasks() bool {
	s.mu.Lock()
	reports := make([]*report, 0, len(s.reports))
	for item := range s.reports {
		reports = append(reports, item)
	}
	s.mu.Unlock()
	for _, item := range reports {
		if item.running() {
			return true
		}
	}
	return false
}
