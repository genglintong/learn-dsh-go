package harness

import (
	"context"
	"testing"
)

func TestDeep429NoTransferThroughApproval(t *testing.T) {
	for _, ex := range []struct {
		start, after, deny bool
		want               Code
		bodies             int
	}{
		{true, true, false, "", 1},
		{true, false, false, "UNKNOWN_TOOL", 0},
		{false, true, false, "UNKNOWN_TOOL", 0},
		{false, false, true, "HOOK_DENIED", 0},
	} {
		live, bodies, checks := ex.start, 0, 0
		r, err := NewSDKRegistry("", Tool{Definition: definition("label", "print", nil),
			Current: func() bool { return live },
			Run:     func(map[string]any) (string, bool) { bodies++; return "printed", true },
		})
		if err != nil {
			t.Fatal(err)
		}
		call := ToolCall{Function: ToolFunction{Name: "label", Arguments: "{}"}}
		run, out := r.prepare(call, func(context.Context, ToolCall, map[string]any) (*ToolOutput, error) {
			checks++
			live = ex.after
			if ex.deny {
				return &ToolOutput{Code: "HOOK_DENIED"}, nil
			}
			return nil, nil
		})
		if run != nil {
			out = run(t.Context())
		}
		if checks != 1 || out.code != ex.want || bodies != ex.bodies {
			t.Fatalf("before=%t after=%t deny=%t checks=%d code=%s bodies=%d", ex.start, ex.after, ex.deny, checks, out.code, bodies)
		}
	}
}
