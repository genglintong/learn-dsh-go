package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestObserverContract(t *testing.T) {
	raw, e := os.ReadFile("../../../tests/fixtures/job-view.json")
	if e != nil {
		t.Fatal(e)
	}
	var fixture map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"events", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			cfg := Default()
			cfg.Controls = true
			cfg.Retain = 8
			cfg.SettledRetain = 4
			cfg.Inline = 0
			r := New(cfg)
			defer r.Close()
			ctx, stop := context.WithTimeout(t.Context(), 3*time.Second)
			defer stop()
			var log, other, all, once []string
			var lock sync.Mutex
			var initial OutputRead
			removed := make(chan struct{})
			observed := make(chan struct{})
			add := func(dst *[]string) func(JobEvent) {
				return func(evt JobEvent) {
					line := eventText(evt)
					lock.Lock()
					*dst = append(*dst, line)
					lock.Unlock()
				}
			}
			off := r.Subscribe(Filter{Owner: "A"}, func(evt JobEvent) {
				add(&log)(evt)
				if evt.Type == "registered" {
					snapshot, err := r.ReadAt("A", evt.Job.ID, 0)
					if err != nil {
						t.Error(err)
					}
					initial = snapshot
				}
				if evt.Type == "settled" {
					close(observed)
				}

			})
			defer off()
			defer r.Subscribe(Filter{Owner: "B"}, add(&other))()
			defer r.Subscribe(Filter{All: true}, func(e JobEvent) {
				add(&all)(e)
				if e.Type == "removed" {
					close(removed)
				}
			})()
			first := r.Subscribe(Filter{Owner: "A"}, add(&once))
			defer first()
			receive := make(chan Handle, 1)
			finish := make(chan Outcome, 1)
			owner := Owner{ID: "A", Record: func(string, any) error { return nil }}
			id, issue := r.Start(ctx, owner, Task{ID: "unit", Kind: "workflow", Label: "sum", Seed: Seed{Progress: "opening", Chunks: []Chunk{{Text: "a", Channel: "log"}}},
				Produce: func(ctx context.Context, h Handle) Outcome {
					receive <- h
					select {
					case <-ctx.Done():
						return Outcome{Status: "killed"}
					case answer := <-finish:
						return answer
					}
				}})
			if issue.Code != "" {
				t.Fatal(issue.Code)
			}
			first()
			compare := func(key string, actual any) {
				t.Helper()
				data, err := json.Marshal(actual)
				if err != nil {
					t.Fatal(err)
				}
				var want, got any
				if json.Unmarshal(fixture[key], &want) != nil || json.Unmarshal(data, &got) != nil || !reflect.DeepEqual(want, got) {
					t.Errorf("%s got %s", key, data)
				}
			}
			compare("initial", initial)
			peek := func(n int64) OutputRead {
				t.Helper()
				v, err := r.ReadAt("A", id, n)
				if err != nil {
					t.Fatal(err)
				}
				return v
			}
			compare("initial", peek(0))
			if v := peek(99); v.Next != 1 || len(v.Chunks) != 0 || v.Lossy {
				t.Fatal(v)
			}
			if _, err := r.ReadAt("B", id, 0); !errors.Is(err, ErrForeign) {
				t.Fatal(err)
			}
			if _, err := r.ReadAt("A", id, -1); err == nil {
				t.Fatal("negative offset")
			}
			if _, err := r.ReadAt("A", id, 1<<54); err == nil {
				t.Fatal("unsafe offset")
			}
			if err := r.Remove("A", id); err == nil {
				t.Fatal("running")
			}
			h := <-receive
			if mode == "events" {
				h.UpdateProgress("quote")
				h.Append("价7", "stdout")
				h.Append("Q", "stderr")
				mid := peek(2)
				compare("middle", mid)
				mid.Chunks[0].Text = "edit"
				compare("middle", peek(2))
				h.Append("A🍐BCDE", "log")
				compare("loss", peek(0))
			}
			waited := make(chan JobView, 1)
			go func() {
				v, err := r.Wait(ctx, "A", id, time.Second)
				if err != nil {
					t.Error(err)
				}
				waited <- v
			}()
			for {
				r.mu.Lock()
				active := r.jobs[id].waiters > 0
				r.mu.Unlock()
				if active {
					break
				}
				select {
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				case <-time.After(time.Millisecond):
				}
			}
			if mode == "events" {
				finish <- Outcome{Status: "completed", Result: "42"}
			} else if out := r.Kill("A", id, ""); out.Code != "" {
				t.Fatal(out.Code)
			}
			end := <-waited
			select {
			case <-observed:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if end.Progress != "" {
				t.Fatal(end.Progress)
			}
			if mode == "events" {
				if end.Status != "completed" {
					t.Fatal(end.Status)
				}
				compare("loss", peek(0))
				read, err := r.Consume("A", id)
				if err != nil || read.Result != "42" || !read.Lossy {
					t.Fatal(err, read)
				}
				compare("after", peek(0))
				another, _ := r.Consume("A", id)
				if another.Result != "" || len(another.Chunks) > 0 {
					t.Fatal(another)
				}
				compare("after", peek(0))
			} else if end.Status != "killed" {
				t.Fatal(end.Status)
			}
			h.Append("late", "stdout")
			if err := r.Remove("A", id); err != nil {
				t.Fatal(err)
			}
			select {
			case <-removed:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if _, err := r.ReadAt("A", id, 0); !errors.Is(err, ErrMissing) {
				t.Fatal(err)
			}
			lock.Lock()
			defer lock.Unlock()
			compare(mode, log)
			compare(mode, all)
			if len(other) != 0 || !slices.Equal(once, log[:1]) {
				t.Fatal(other, once)
			}
		})
	}
}
func eventText(e JobEvent) string {
	switch e.Type {
	case "output":
		return fmt.Sprint("output ", e.Total)
	case "settled":
		return fmt.Sprintf("settled %s %s %t", e.Job.Status, e.Cause, e.Awaited)
	default:
		s := e.Type + " " + e.Job.Status
		if e.Job.Progress != "" {
			s += " " + e.Job.Progress
		}
		return s
	}
}

func TestObserverShutdown(t *testing.T) {
	cfg := Default()
	cfg.Controls = true
	r := New(cfg)
	var got []string
	ended := make(chan struct{})
	var mu sync.Mutex
	defer r.Subscribe(Filter{All: true}, func(e JobEvent) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, eventText(e))
		if e.Type == "removed" {
			close(ended)
		}
	})()
	_, issue := r.Start(t.Context(), Owner{ID: "A"}, Task{ID: "unit", Kind: "workflow", Label: "sum",
		Seed:    Seed{Progress: "opening", Chunks: []Chunk{{Text: "a", Channel: "log"}}},
		Produce: func(ctx context.Context, _ Handle) Outcome { <-ctx.Done(); return Outcome{Status: "killed"} }})
	if issue.Code != "" {
		t.Fatal(issue.Code)
	}
	r.Close()
	select {
	case <-ended:
	case <-time.After(time.Second):
		t.Error("viewer retained a stale job")
	}
	mu.Lock()
	defer mu.Unlock()
	raw, err := os.ReadFile("../../../tests/fixtures/job-view.json")
	var fixture struct{ Shutdown []string }
	if err != nil || json.Unmarshal(raw, &fixture) != nil || !slices.Equal(fixture.Shutdown, got) || len(r.Snapshots("A")) != 0 {
		t.Fatal(got)
	}
}
