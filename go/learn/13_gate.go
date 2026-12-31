package learn

import (
	"context"
	"dsh-lesson/harness"
)

type Approve func(context.Context, string) bool

func EditGate(allow Approve) harness.SDKToolGate {
	return func(ctx context.Context, call harness.ToolCall, args map[string]any) (*harness.ToolOutput, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if call.Function.Name == "read" {
			return nil, nil
		}
		name, _ := args["file_path"].(string)
		known := call.Function.Name == "write" || call.Function.Name == "edit"
		if known && name != "" && allow != nil && allow(ctx, name) {
			return nil, nil
		}
		return &harness.ToolOutput{Text: "approval_denied", Code: "approval_denied"}, nil
	}
}
