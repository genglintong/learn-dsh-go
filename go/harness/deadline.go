package harness

import (
	"context"
	"fmt"
	"time"
)

// Each invocation owns a different cause. If a caller, another deadline
// or a sibling cancels first, the wrapper may not claim that cancellation.
type callBudget struct{ ms int }

func (b *callBudget) Error() string { return fmt.Sprintf("tool call timed out after %dms", b.ms) }

func (r Registry) WithTimeoutPolicy() Registry {
	r.timed = true
	return r
}

// runWithDeadline never races a returned value against a second goroutine.
// It signals cancellation and waits for the producer to release its resources.
func runWithDeadline(parent context.Context, ms int, next func(context.Context) toolOutcome) toolOutcome {
	if ms <= 0 {
		return next(parent)
	}
	owner := &callBudget{ms}
	ctx, cancel := context.WithTimeoutCause(parent, time.Duration(ms)*time.Millisecond, owner)
	defer cancel()
	result := next(ctx)
	if context.Cause(ctx) != owner {
		return result
	}
	out := &ToolOutput{Text: "Error: " + owner.Error(), Code: "TOOL_TIMEOUT", ErrorName: "ToolTimeoutError", OmitErrorReason: true}
	return toolOutcome{text: out.Text, code: out.Code, detail: out}
}
