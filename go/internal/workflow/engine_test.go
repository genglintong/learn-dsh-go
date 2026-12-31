package workflow

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func order(t *testing.T, cfg Config, source string) *Run {
	t.Helper()
	r, e := Prepare(cfg, map[string]any{"script": source, "meta": map[string]any{"name": "order", "description": "test"}})
	if r == nil {
		t.Fatal("prepare", e.Code, e.Text)
	}
	t.Cleanup(r.Close)
	return r
}
func TestWorkflowPipeline(t *testing.T) {
	// The first item cannot finish until a later item reaches its second
	// stage. Waiting for the entire batch before resuming would deadlock.
	cfg := Default()
	cfg.Parallel = 2
	r := order(t, cfg, `return pipeline(["first","next"],v=>agent(v),(v,orig)=>orig=="next"?agent("release"):v)`)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	ready := make(chan struct{})
	var trace []string
	h := Hooks{Start: func(ctx context.Context, req Request) (Child, error) {
		return Child{ID: req.Prompt, Wait: func(ctx context.Context) Report {
			switch req.Prompt {
			case "first":
				select {
				case <-ready:
				case <-ctx.Done():
				}
			case "release":
				close(ready)
			}
			return Report{true, req.Prompt}
		}}, nil
	}, Event: func(kind string, data map[string]any) { trace = append(trace, fmt.Sprint(kind, data["seq"])) }}
	got := r.Drive(ctx, h)
	if got.Reason != "completed" || got.Count != 3 || got.Rendered != "[\n  \"first\",\n  \"release\"\n]" {
		t.Fatal(got, trace)
	}
	if !strings.HasPrefix(strings.Join(trace, " "), "agent-start1 agent-start2 agent-end2 agent-start3") {
		t.Fatal(trace)
	}
}
func TestWorkflowBusy(t *testing.T) {
	cfg := Default()
	cfg.SyncMS = 125
	r := order(t, cfg, "while(true){}")
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	got := r.Drive(ctx, Hooks{})
	if got.Reason != "error" || !strings.Contains(got.Error, "timed out") {
		t.Fatal(got)
	}
}
func TestWorkflowChildDrain(t *testing.T) {
	for _, slots := range []int{1, 2} {
		t.Run(fmt.Sprintf("slots=%d", slots), func(t *testing.T) {
			cfg := Default()
			cfg.Parallel = slots
			r := order(t, cfg, "return parallel([()=>agent('hold'),()=>agent('stop')])")
			parent, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			var started, ended []string
			returned := make(chan struct{}, 2)
			got := r.Drive(parent, Hooks{Start: func(_ context.Context, req Request) (Child, error) {
				started = append(started, req.Prompt)
				if req.Prompt == "stop" {
					cancel()
				}
				return Child{ID: req.Prompt, Wait: func(ctx context.Context) Report {
					// With one slot, stop is queued behind hold and cannot
					// trigger cancellation. Cancel from the parent instead.
					if slots == 1 && req.Prompt == "hold" {
						cancel()
					}
					<-ctx.Done()
					returned <- struct{}{}
					return Report{}
				}}, nil
			}, Event: func(kind string, row map[string]any) {
				if kind == "agent-end" {
					ended = append(ended, row["outcome"].(string))
				}
			}})
			// A deadline also stops Drive, but it means the intended trigger failed.
			if parent.Err() != context.Canceled || got.Reason != "cancelled" {
				t.Fatalf("cancel = %v, reason = %s, started = %v", parent.Err(), got.Reason, started)
			}
			if !slices.Equal(started, []string{"hold", "stop"}[:slots]) || len(returned) != slots ||
				!slices.Equal(ended, []string{"cancelled", "cancelled"}[:slots]) {
				t.Fatalf("started = %v, returned = %d, outcomes = %v", started, len(returned), ended)
			}
		})
	}
}
