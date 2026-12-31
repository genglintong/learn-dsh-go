package main

import (
	"context"
	"encoding/json"
	"slices"
	"sync/atomic"
	"testing"
)

// TestCommandBoundary follows the same synthetic line through the two adapters.
func TestCommandBoundary(t *testing.T) {
	const line = "/feedback price"
	var calls atomic.Int32
	runLocalScenario(t, t.TempDir(), "commands", func(_ context.Context, in scriptInput) scriptBlock {
		calls.Add(1)
		if !in.has(line) {
			t.Error("回环模型应收到原始斜杠文字")
		}
		return scriptBlock{Type: "text", Text: "done"}
	}, func(s localScenario) {
		var events []string
		s.client.Notify = func(method string, raw json.RawMessage) {
			var p struct{ Event struct{ Type string } }
			if method == "session.event" && json.Unmarshal(raw, &p) == nil {
				switch p.Event.Type {
				case "command/run", "feedback/record", "command/done":
					events = append(events, p.Event.Type)
				}
			}
		}
		s.call("commands/execute", map[string]string{"sessionId": "desk", "line": line})
		if calls.Load() != 0 || !slices.Equal(events, []string{"command/run", "feedback/record", "command/done"}) {
			t.Fatal(events, calls.Load())
		}
		t.Log("宿主", events, "模型调用", calls.Load())
		s.call("session/query", map[string]any{"sessionId": "desk", "contentBlocks": []map[string]string{{"type": "text", "text": line}}})
		s.call("session/wait", map[string]string{"sessionId": "desk"})
		if calls.Load() != 1 || len(events) != 3 {
			t.Fatal(events, calls.Load())
		}
		t.Log("SDK 查询新增反馈事件", len(events)-3, "模型调用", calls.Load())
	})
}
