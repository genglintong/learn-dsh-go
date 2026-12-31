package harness

import (
	"context"
	"testing"
)

func TestDeep431OnlyRegisteredBindingsBypassPolicy(t *testing.T) {
	tool := func(name string) Tool { return Tool{Definition: definition(name, name, nil)} }
	root, _ := NewSDKRegistry("", tool("run_code"))
	bound, _ := NewSDKRegistry("", tool("read"))
	view := root.WithProgramBindings(bound)
	if _, blocked := root.rejectBinding("read"); blocked {
		t.Fatal("the original registry changed")
	}
	if _, blocked := view.rejectBinding("ghost"); blocked {
		t.Fatal("an unknown name is not a program binding")
	}
	checks := 0
	gate := func(context.Context, ToolCall, map[string]any) (*ToolOutput, error) {
		checks++
		return &ToolOutput{Code: "HOOK_DENIED"}, nil
	}
	try := func(name string) toolOutcome {
		run, out := view.prepare(ToolCall{Function: ToolFunction{Name: name, Arguments: "{}"}}, gate)
		if run != nil {
			return run(t.Context())
		}
		return out
	}
	if got := try("read"); got.code != "UNKNOWN_TOOL" || got.text != `Error: unknown tool "read"; tools you can call directly: run_code` || checks != 0 {
		t.Fatalf("direct binding leaked into policy: %#v, checks=%d", got, checks)
	}
	if got := try("ghost"); got.code != "HOOK_DENIED" || checks != 1 {
		t.Fatal("the ordinary missing tool should reach policy")
	}
}
