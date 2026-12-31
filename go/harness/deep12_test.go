package harness

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func TestDeep12RefillAndBarrier(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	cStarted := make(chan struct{})
	var live, price atomic.Int32
	var bad atomic.Bool
	price.Store(7)
	read := Tool{Definition: definition("price", "read", nil), ConcurrencySafe: readOnlyTool,
		RunCallContent: func(ctx context.Context, _ map[string]any, id string) ToolOutput {
			if live.Add(1) > 2 {
				bad.Store(true)
			}
			defer live.Add(-1)
			switch id {
			case "A":
				select {
				case <-cStarted:
				case <-ctx.Done():
					return ToolOutput{Code: ToolAborted}
				}
			case "C":
				close(cStarted)
			}
			if id == "D" && price.Load() != 9 || id != "D" && price.Load() != 7 {
				bad.Store(true)
			}
			return ToolOutput{Text: id}
		}}
	write := Tool{Definition: definition("update", "write", nil), Run: func(map[string]any) (string, bool) {
		if live.Load() != 0 {
			bad.Store(true)
		}
		price.Store(9)
		return "W", true
	}}
	reg, err := NewSDKRegistry("", read, write)
	if err != nil {
		t.Fatal(err)
	}
	var calls []ToolCall
	for _, id := range []string{"A", "B", "C", "W", "D"} {
		name := "price"
		if id == "W" {
			name = "update"
		}
		calls = append(calls, toolCall(id, name, "{}"))
	}
	var admitted, settled []string
	err = executeToolBatch(ctx, reg, calls, 2, func(c ToolCall) error {
		if c.ID == "W" && len(settled) != 3 || c.ID == "D" && len(settled) != 4 {
			bad.Store(true)
		}
		admitted = append(admitted, c.ID)
		return nil
	}, func(c ToolCall, v toolOutcome) error {
		if c.ID != v.text || v.code != "" {
			bad.Store(true)
		}
		settled = append(settled, c.ID)
		return nil
	}, nil)
	want := []string{"A", "B", "C", "W", "D"}
	if err != nil || bad.Load() || !slices.Equal(admitted, want) || !slices.Equal(settled, want) {
		t.Fatalf("B 要给 C 腾出槽，W 独占。开始 %v，结算 %v，错误 %v", admitted, settled, err)
	}
}

func TestDeep12CancelledBeforeDispatch(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	reg, _ := NewRegistry("")
	var starts, ends int
	err := executeToolBatch(ctx, reg, []ToolCall{toolCall("a", "catalog_status", "{}")}, 2,
		func(c ToolCall) error { starts++; return nil },
		func(c ToolCall, v toolOutcome) error {
			ends++
			if v.code != ToolAbortedBeforeDispatch {
				t.Errorf("不得启动工具体，实际 %s", v.code)
			}
			return nil
		}, nil)
	if !errors.Is(err, context.Canceled) || starts != 1 || ends != 1 {
		t.Fatalf("取消也要配对，开始 %d，结束 %d，错误 %v", starts, ends, err)
	}
}

func TestDeep12DrainOnStartFailure(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	entered, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	tool := Tool{Definition: definition("wait", "read", nil), ConcurrencySafe: readOnlyTool,
		RunContext: func(ctx context.Context, _ map[string]any) (string, bool) {
			close(entered)
			select {
			case <-release:
			case <-ctx.Done():
			}
			close(finished)
			return "done", true
		}}
	reg, _ := NewSDKRegistry("", tool)
	failure := errors.New("cannot persist B")
	err := executeToolBatch(ctx, reg, []ToolCall{toolCall("A", "wait", "{}"), toolCall("B", "wait", "{}")}, 2,
		func(c ToolCall) error {
			if c.ID == "B" {
				select {
				case <-entered:
				case <-ctx.Done():
					return ctx.Err()
				}
				close(release)
				return failure
			}
			return nil
		}, func(ToolCall, toolOutcome) error { return nil }, nil)
	if !errors.Is(err, failure) || ctx.Err() != nil {
		t.Fatalf("应返回 B 的记录错误，实际 %v", err)
	}
	select {
	case <-finished:
	default:
		t.Fatal("返回时 A 还没退出")
	}
}
