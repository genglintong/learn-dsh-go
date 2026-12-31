package main

import (
	"context"
	"dsh-lesson/harness"
	"testing"
)

func TestDeep175Guard(t *testing.T) {
	m := &workflowMember{schema: map[string]any{"type": "object"}}
	s := sdkSession{child: &sdkChild{flow: m}}
	pending := false
	calls := 0
	prior := func(context.Context, harness.ToolCall, map[string]any) (*harness.ToolOutput, error) {
		calls++
		return nil, nil
	}
	gate := s.structuredGate(prior, func() bool { return pending })
	check := func(block bool) {
		t.Helper()
		denied, err := gate(t.Context(), harness.ToolCall{}, nil)
		if err != nil || block != (denied != nil && denied.IsError) {
			t.Fatal(block, denied, err)
		}
	}
	check(false)
	pending = true
	check(true)
	pending = false
	check(false)
	m.captured = map[string]any{}
	check(true)
	if calls != 2 {
		t.Fatal(calls)
	}
}
