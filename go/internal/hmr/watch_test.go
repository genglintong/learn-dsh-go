package hmr

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(4 * time.Second):
		t.Fatal("event did not settle")
	}
	var v T
	return v
}
func TestHMRExclusive(t *testing.T) {
	var q Queue
	trace := []int{}
	gate := make(chan struct{})
	entered := make(chan struct{})
	one, two := make(chan error, 1), make(chan error, 1)
	fail := errors.New("fault")
	go func() {
		one <- q.RunExclusive(t.Context(), func(context.Context) error {
			trace = append(trace, 1)
			close(entered)
			<-gate
			trace = append(trace, 2)
			return fail
		})
	}()
	receive(t, entered)
	cancelCtx, cancel := context.WithCancel(t.Context())
	failWait := make(chan error, 1)
	go func() { failWait <- q.RunExclusive(cancelCtx, func(context.Context) error { return fail }) }()
	cancel()
	if !errors.Is(receive(t, failWait), context.Canceled) {
		t.Fatal("waiter held the queue")
	}
	go func() {
		two <- q.RunExclusive(t.Context(), func(context.Context) error { trace = append(trace, 3); return nil })
	}()
	select {
	case <-two:
		t.Fatal("second operation started early")
	case <-time.After(20 * time.Millisecond):
	}
	close(gate)
	if receive(t, one) != fail {
		t.Fatal("lost operation error")
	}
	must(t, receive(t, two))
	same(t, trace, []int{1, 2, 3})
}
func TestHMRNested(t *testing.T) {
	var q Queue
	noop := func(context.Context) error { return nil }
	must(t, q.RunExclusive(t.Context(), func(ctx context.Context) error {
		if q.RunExclusive(ctx, noop) != ErrNested {
			t.Fatal("nested work must fail")
		}
		return nil
	}))
	must(t, q.RunExclusive(t.Context(), noop))
	must(t, q.RunExclusive(t.Context(), q.Close))
	if q.RunExclusive(t.Context(), noop) != ErrClosed {
		t.Fatal("closed queue accepted work")
	}
}
func watcher(t *testing.T) *WatchSet { return &WatchSet{Interval: 10 * time.Millisecond} }
func observe(t *testing.T, s *WatchSet, name string, fn func(context.Context) error) *Watch {
	t.Helper()
	w, e := s.Watch(t.Context(), name, fn)
	must(t, e)
	t.Cleanup(func() { must(t, w.Close(context.Background())) })
	return w
}
func TestHMRWatch(t *testing.T) {
	_, p, _ := source(t)
	seen := make(chan string, 8)
	observe(t, watcher(t), p, func(context.Context) error { b, _ := os.ReadFile(p); seen <- string(b); return nil })
	write(t, p+".other", "ignored", 8000)
	time.Sleep(25 * time.Millisecond)
	write(t, p, "stock", 10000)
	same(t, receive(t, seen), "stock")
	write(t, p+".next", "next", 12000)
	must(t, os.Rename(p+".next", p))
	same(t, receive(t, seen), "next")
	must(t, os.Remove(p))
	same(t, receive(t, seen), "")
}
func TestHMRAlias(t *testing.T) {
	dir := t.TempDir()
	real, alias := filepath.Join(dir, "folder"), filepath.Join(dir, "shortcut")
	must(t, os.Mkdir(real, 0700))
	must(t, os.Symlink(real, alias))
	s := watcher(t)
	noop := func(context.Context) error { return nil }
	first := observe(t, s, filepath.Join(real, "x"), noop)
	if _, e := s.Watch(t.Context(), filepath.Join(alias, "x"), noop); e != ErrRegistered {
		t.Fatal("duplicate path")
	}
	must(t, first.Close(t.Context()))
	observe(t, s, filepath.Join(alias, "x"), noop)
}
func TestHMRCoalesce(t *testing.T) {
	_, p, _ := source(t)
	var active, peak atomic.Int32
	block := make(chan struct{})
	events := make(chan string, 10)
	w := observe(t, watcher(t), p, func(context.Context) error {
		n := active.Add(1)
		if n > peak.Load() {
			peak.Store(n)
		}
		events <- "start"
		<-block
		events <- "end"
		active.Add(-1)
		return nil
	})
	write(t, p, "open", 10000)
	same(t, receive(t, events), "start")
	for range 3 {
		w.signal()
	}
	close(block)
	for _, kind := range []string{"end", "start", "end"} {
		same(t, receive(t, events), kind)
	}
	must(t, w.Close(t.Context()))
	if peak.Load() != 1 || len(events) != 0 {
		t.Fatal("refreshes must merge while running")
	}
}
func TestHMRDrain(t *testing.T) {
	_, p, _ := source(t)
	block, entered := make(chan struct{}), make(chan struct{})
	w := observe(t, watcher(t), p, func(context.Context) error { close(entered); <-block; return nil })
	write(t, p, "start", 12000)
	receive(t, entered)
	done := make(chan error, 1)
	go func() { done <- w.Close(t.Context()) }()
	select {
	case <-done:
		close(block)
		t.Fatal("returned with active refresh")
	case <-time.After(40 * time.Millisecond):
	}
	close(block)
	must(t, receive(t, done))
	ready := make(chan *Watch, 1)
	own := observe(t, watcher(t), p+".second", func(ctx context.Context) error { done <- (<-ready).Close(ctx); return nil })
	ready <- own
	write(t, p+".second", "watch", 13000)
	must(t, receive(t, done))
}
func TestHMRMissing(t *testing.T) {
	_, p, _ := source(t)
	s := watcher(t)
	write(t, p, "stock", 12000)
	if _, e := s.Watch(t.Context(), filepath.Join(p, "invalid"), nil); e == nil {
		t.Fatal("non-directory parent")
	}
	nested := filepath.Join(filepath.Dir(p), "one", "two", "home.yaml")
	seen := make(chan string, 2)
	observe(t, s, nested, func(context.Context) error { b, _ := os.ReadFile(nested); seen <- string(b); return nil })
	for i, label := range []string{"version", "replaced"} {
		write(t, nested, label, int64(14000+i*2000))
		same(t, receive(t, seen), label)
	}
}
func TestHMRRecovery(t *testing.T) {
	_, p, _ := source(t)
	s := watcher(t)
	out := make(chan string, 3)
	s.OnError = func(error) { out <- "warning" }
	write(t, p, "bad", 23000)
	var trace []string
	w := observe(t, s, p, func(context.Context) error {
		b, _ := os.ReadFile(p)
		trace = append(trace, string(b))
		if string(b) == "bad" {
			return errors.New("parse")
		}
		out <- "done"
		return nil
	})
	same(t, receive(t, out), "warning")
	write(t, p, "repair", 25000)
	same(t, receive(t, out), "done")
	must(t, w.Close(t.Context()))
	if !slices.Equal(trace, []string{"bad", "repair"}) {
		t.Fatal("missing recovery")
	}
}
