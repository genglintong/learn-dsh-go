package harness

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestSiblingNameLifetime(t *testing.T) {
	var n ChildNames
	name := "price"
	var success atomic.Int32
	var wg sync.WaitGroup
	for range 24 {
		wg.Go(func() {
			got, finish, code := n.Reserve(&name)
			if code == "DUPLICATE_AGENT_NAME" {
				return
			}
			if code != "" || got != name {
				t.Errorf("reserve: %q %s", got, code)
				return
			}
			success.Add(1)
			finish(true)
			finish(false)
		})
	}
	wg.Wait()
	if success.Load() != 1 {
		t.Fatalf("%d names granted", success.Load())
	}
	first, old, code := n.Reserve(nil)
	if first != "agent-1" || code != "" {
		t.Fatal(first, code)
	}
	old(false)
	retry, publish, code := n.Reserve(nil)
	if code != "" || retry != first {
		t.Fatal("name was not released")
	}
	old(false)
	if _, _, code = n.Reserve(&first); code != "DUPLICATE_AGENT_NAME" {
		t.Fatal("stale release dropped a pending reservation")
	}
	publish(true)
}

type teamModel func(context.Context, []Message, []ToolDefinition) (Message, error)

func (m teamModel) Complete(ctx context.Context, in []Message, tools []ToolDefinition) (Message, error) {
	return m(ctx, in, tools)
}

func TestDelegateJoinsEarlyAndCancelledWork(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	calls := 0
	lead := teamModel(func(ctx context.Context, in []Message, tools []ToolDefinition) (Message, error) {
		calls++
		return Message{Role: "assistant", Content: "no tasks"}, nil
	})
	if _, err := Delegate(ctx, lead, Scripted{}, "report 3", 2); !errors.Is(err, context.Canceled) || calls != 0 {
		t.Fatal("started after cancellation")
	}
	res, err := Delegate(t.Context(), lead, Scripted{}, "report 3", 2)
	if err != nil || res.Text != "no tasks" || len(res.Notices)+len(res.Activations) != 0 {
		t.Fatal("unexpected child", err)
	}

	// Force every worker to be inside Complete before the lead fails. A
	// genuinely joined call must return only after all workers leave it.
	started := make(chan struct{}, MaxChildren)
	var exited atomic.Int32
	worker := teamModel(func(ctx context.Context, in []Message, tools []ToolDefinition) (Message, error) {
		started <- struct{}{}
		<-ctx.Done()
		exited.Add(1)
		return Message{}, ctx.Err()
	})
	stop := errors.New("parent failed")
	lead = teamModel(func(ctx context.Context, in []Message, tools []ToolDefinition) (Message, error) {
		if len(in) == 1 {
			var batch []ToolCall
			for _, id := range []string{"a", "b", "c", "d"} {
				batch = append(batch, toolCall(id, "subagent", `{"description":"query","prompt":"status"}`))
			}
			return assistantCalls(batch...), nil
		}
		for range MaxChildren {
			<-started
		}
		return Message{}, stop
	})
	if _, err := Delegate(t.Context(), lead, worker, "query", 2); err != stop || exited.Load() != MaxChildren {
		t.Fatalf("parent returned before cleanup: %d, %v", exited.Load(), err)
	}
}

func TestDelegateTaskValidation(t *testing.T) {
	for _, tt := range []struct {
		desc, prompt string
		want         bool
	}{
		{"quote", " total 4 ", true}, {"", "a", false}, {"x", "\n", false},
		{strings.Repeat("x", 256), strings.Repeat("a", 4096), true},
		{strings.Repeat("x", 257), "a", false}, {"x", strings.Repeat("茶", 1366), false},
	} {
		task, ok := parseChildTask(map[string]any{"description": tt.desc, "prompt": tt.prompt})
		if ok != tt.want || (ok && (task.Prompt != tt.prompt || task.Label != tt.desc)) {
			t.Fatalf("wrong acceptance for %d, %d bytes", len(tt.desc), len(tt.prompt))
		}
	}
}
