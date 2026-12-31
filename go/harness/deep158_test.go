package harness

import (
	"context"
	"slices"
	"testing"
)

func TestDeep158Subcalls(t *testing.T) {
	tool := Tool{Definition: ToolDefinition{Type: "function", Function: ToolSchema{Name: "read"}}, RunContent: func(ctx context.Context, args map[string]any) ToolOutput {
		return ToolOutput{Text: "7", Meta: map[string]any{"n": 7}}
	}}
	r, err := NewSDKRegistry("", tool)
	if err != nil {
		t.Fatal(err)
	}
	list := []ToolCall{{ID: "a", Function: ToolFunction{Name: "read", Arguments: "{}"}}, {ID: "b", Function: ToolFunction{Name: "read", Arguments: "{}"}}}
	var trace []string
	err = r.RunSubcalls(t.Context(), list, 1, func(c ToolCall) error { trace = append(trace, c.ID); return nil }, func(c ToolCall, v ToolOutput) error {
		if c.ID == "a" && (v.Text != "7" || v.Meta["n"] != 7) {
			t.Fatal("lost result")
		}
		if c.ID == "b" && v.Code != "DENIED" {
			t.Fatal("gate bypass")
		}
		trace = append(trace, "done-"+c.ID)
		return nil
	}, func(ctx context.Context, c ToolCall, args map[string]any) (*ToolOutput, error) {
		if c.ID == "b" {
			return &ToolOutput{Code: "DENIED", Text: "not allowed"}, nil
		}
		return nil, nil
	})
	if err != nil || !slices.Equal(trace, []string{"a", "done-a", "b", "done-b"}) {
		t.Fatal(trace, err)
	}
}
