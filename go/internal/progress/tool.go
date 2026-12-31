package progress

import (
	"context"
	"dsh-lesson/harness"
)

func Tool(parallel bool, write func([]Item) error) harness.Tool {
	instruction := "While work remains, keep exactly one todo `in_progress`. "
	if parallel {
		instruction = "While work remains, keep the todos being worked on `in_progress`, several only when work runs in parallel. "
	}
	definition := harness.ToolDefinition{Type: "function", Function: harness.ToolSchema{
		Name: ToolName, Description: "Record and update a task list to plan multi-step work and show progress; skip it for trivial single-step tasks. Add one todo per concrete step before you start. " + instruction + "Mark each todo `completed` as soon as it is done.",
		Parameters: map[string]any{
			"type": "object", "required": []string{"todos"}, "properties": map[string]any{
				"todos": map[string]any{"type": "array", "description": "The COMPLETE task list, replacing any previous list.", "items": map[string]any{
					"type": "object", "additionalProperties": false, "required": []string{"content", "status"}, "properties": map[string]any{
						"content": map[string]string{"type": "string", "description": "What the task is — a short imperative line."},
						"status":  map[string]any{"type": "string", "description": "pending (not started) | in_progress (now) | completed (done).", "enum": []string{Pending, Active, Completed}},
					}}}}},
	}}
	// A snapshot replaces another one. Do not opt this tool into parallel dispatch.
	return harness.Tool{Definition: definition, RunContent: func(ctx context.Context, args map[string]any) harness.ToolOutput {
		items, err := Parse(args, parallel)
		if err != nil {
			return harness.ToolOutput{Code: "INVALID_ARGS", ErrorName: "ToolArgsError", Text: "Error: invalid arguments: " + err.Error(), OmitErrorReason: true}
		}
		if ctx.Err() != nil {
			return harness.ToolOutput{Code: harness.ToolAborted, Text: "Error: tool call aborted"}
		}
		if write == nil {
			return harness.ToolOutput{Code: "TOOL_CONTEXT_UNAVAILABLE", ErrorName: "ToolContextUnavailableError", Text: "Error: todo_write requires an owning agent session", OmitErrorReason: true}
		}
		if err := write(items); err != nil {
			return harness.ToolOutput{Code: "TOOL_EXECUTION_FAILED", Text: "Error: unable to record todo list"}
		}
		return harness.ToolOutput{Text: Summary(items)}
	}}
}
