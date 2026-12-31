package learn

import (
	"context"
	"dsh-lesson/harness"
)

// Fetch may finish in any order. Only declare independent reads safe.
func ReadBatch(ctx context.Context, fetch func(context.Context, string) string) (harness.Result, error) {
	tool := harness.Tool{
		Definition:      harness.ToolDefinition{Type: "function", Function: harness.ToolSchema{Name: "lookup"}},
		ConcurrencySafe: func(any) bool { return true },
		RunCallContent: func(ctx context.Context, _ map[string]any, id string) harness.ToolOutput {
			return harness.ToolOutput{Text: fetch(ctx, id)}
		},
	}
	registry, err := harness.NewSDKRegistry("", tool)
	if err != nil {
		return harness.Result{}, err
	}
	app := harness.App{Registry: registry, Model: batchModel{}, Rounds: 2, MaxParallelToolCalls: 2}
	return app.RunSDKObserved(ctx, "lookup", "demo", harness.SDKTurn{})
}

type batchModel struct{}

func (batchModel) Complete(_ context.Context, in []harness.Message, _ []harness.ToolDefinition) (harness.Message, error) {
	reply := harness.Message{Role: "assistant"}
	if len(in) == 1 {
		for _, id := range []string{"A", "B", "C"} {
			reply.ToolCalls = append(reply.ToolCalls, harness.ToolCall{ID: id, Type: "function", Function: harness.ToolFunction{Name: "lookup", Arguments: "{}"}})
		}
	} else {
		for _, m := range in {
			if m.Role == "tool" {
				reply.Content += m.Content
			}
		}
	}
	return reply, nil
}
