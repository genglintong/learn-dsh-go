package hmr

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var ErrRegistered = errors.New("config path already registered")
var ErrDirectory = errors.New("config parent is not a directory")

func CanonicalConfig(name string) (string, error) {
	absolute, e := filepath.Abs(name)
	if e != nil {
		return "", e
	}
	root := filepath.Dir(absolute)
	for {
		s, e := os.Stat(root)
		if e == nil {
			if !s.IsDir() {
				return "", ErrDirectory
			}
			real, e := filepath.EvalSymlinks(root)
			if e != nil {
				return "", e
			}
			rest, e := filepath.Rel(root, absolute)
			if e != nil {
				return "", e
			}
			return filepath.Join(real, rest), nil
		}
		if !os.IsNotExist(e) {
			return "", e
		}
		parent := filepath.Dir(root)
		if parent == root {
			return "", e
		}
		root = parent
	}
}

// WatchSet observes only registered files. Polling their identities also
// handles atomic rename and a parent directory that does not exist yet.
type WatchSet struct {
	mu       sync.Mutex
	paths    map[string]*Watch
	Interval time.Duration
	OnError  func(error)
}
type Watch struct {
	set     *WatchSet
	name    string
	cancel  context.CancelFunc
	dirty   chan struct{}
	done    chan struct{}
	stopped chan struct{}
}
type watchKey struct{}

func (s *WatchSet) Watch(ctx context.Context, path string, refresh func(context.Context) error) (*Watch, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	name, e := CanonicalConfig(path)
	if e != nil {
		return nil, e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.paths[name] != nil {
		return nil, ErrRegistered
	}
	if s.paths == nil {
		s.paths = map[string]*Watch{}
	}
	poll, cancel := context.WithCancel(ctx)
	w := &Watch{set: s, name: name, cancel: cancel, dirty: make(chan struct{}, 1), done: make(chan struct{}), stopped: make(chan struct{})}
	s.paths[name] = w
	interval := s.Interval
	if interval <= 0 {
		interval = 100 * time.Millisecond
	}
	initial := identity(name)
	if initial.info != nil {
		w.signal()
	}
	go w.observe(poll, interval, initial)
	go w.dispatch(poll, context.WithValue(ctx, watchKey{}, w), refresh)
	return w, nil
}

func (w *Watch) signal() {
	select {
	case w.dirty <- struct{}{}:
	default:
	}
}

func (w *Watch) observe(ctx context.Context, interval time.Duration, last Identity) {
	defer close(w.stopped)
	defer func() { w.set.mu.Lock(); delete(w.set.paths, w.name); w.set.mu.Unlock() }()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			next := identity(w.name)
			if !last.equal(next) {
				last = next
				w.signal()
			}
		}
	}
}
func (w *Watch) dispatch(poll, ctx context.Context, refresh func(context.Context) error) {
	defer close(w.done)
	for {
		select {
		case <-poll.Done():
			return
		case <-w.dirty:
			if poll.Err() != nil {
				return
			}
			if e := refresh(ctx); e != nil && w.set.OnError != nil {
				w.set.OnError(e)
			}
		}
	}
}

// A refresh may dispose its own watcher. Stop the observer, but do not
// wait for the refresh itself until called from outside that transaction.
func (w *Watch) Close(ctx context.Context) error {
	w.cancel()
	select {
	case <-w.stopped:
	case <-ctx.Done():
		return ctx.Err()
	}
	if ctx.Value(watchKey{}) == w {
		return nil
	}
	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
