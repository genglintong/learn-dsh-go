package learn

import (
	"context"

	"dsh-lesson/harness"
)

// ReviewWrite is the ordered publication point for one text tool. The callback
// owns the effect. A reviewer owns only the feedback it chooses to publish.
func ReviewWrite(ctx context.Context, deny bool, write func() harness.ToolOutput, inspect func(string) string) harness.ToolOutput {
	result := harness.ToolOutput{Text: "Error: pre-check", Code: "HOOK_DENIED", ErrorName: "HookError"}
	if !deny {
		result = write()
	}
	if reason := inspect(result.Text); reason != "" {
		result = harness.ToolOutput{Text: reason, Code: "HOOK_BLOCKED", ErrorName: "HookError", OmitErrorReason: true}
	}
	if ctx.Err() != nil && !result.IsError && result.Code == "" {
		return harness.ToolOutput{Text: "Error: tool call aborted", Code: harness.ToolAborted, ErrorName: "AbortError"}
	}
	return result
}
