package main

import (
	"dsh-lesson/harness"
	"testing"
)

func TestDeep174Commit(t *testing.T) {
	m := &workflowMember{schema: map[string]any{"type": "object", "required": []any{"n"}, "properties": map[string]any{"n": map[string]any{"type": "integer"}}}}
	s := sdkSession{child: &sdkChild{flow: m}}
	c := harness.ToolCall{Function: harness.ToolFunction{Name: "structured_output"}}
	out := &harness.ToolOutput{ConcludeTurn: true, Structured: map[string]any{"n": 7.0}}
	s.captureStructured(c, harness.Message{IsError: true}, out)
	if m.captured != nil {
		t.Fatal("outer failure")
	}
	out.Structured = map[string]any{"n": "9"}
	s.captureStructured(c, harness.Message{}, out)
	if m.captured != nil {
		t.Fatal("invalid")
	}
	for _, n := range []float64{9, 10} {
		out.Structured = map[string]any{"n": n}
		s.captureStructured(c, harness.Message{}, out)
	}
	if m.captured["n"] != 9.0 {
		t.Fatal(m.captured)
	}
}
