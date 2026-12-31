package toolinput

import (
	"context"
	"testing"

	"dsh-lesson/harness"
)

func TestOrderedArguments(t *testing.T) {
	s := Spec{Name: "check", Parallel: true, Fields: []Field{
		{Name: "action", Kind: "string", Choices: []string{"close", "open"}},
		{Name: "id", Kind: "string", Required: true},
		{Name: "limit", Kind: "integer"}, {Name: "enabled", Kind: "boolean"}, {Name: "paths", Kind: "strings"},
	}}
	attempts := 0
	tool := s.Tool(func(context.Context, map[string]any) harness.ToolOutput {
		attempts++
		return harness.ToolOutput{Text: "ok"}
	})
	if !tool.ConcurrencySafe(nil) {
		t.Error("read-only policy lost")
	}
	bad := map[string]any{"action": "invalid", "limit": 1.5, "enabled": "false", "paths": []any{"a", nil, "b", false}}
	want := `missing required property "id"; "action" must be one of ["close","open"]; "limit" must be an integer; "enabled" must be a boolean; "paths[1]" must be a string; "paths[3]" must be a string`
	if got := s.Issues(bad); got != want {
		t.Errorf("unexpected order: %s", got)
	}
	if out := tool.RunContent(context.Background(), bad); out.Code != "INVALID_ARGS" || attempts != 0 {
		t.Fatal("validation did not stop execution")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	good := map[string]any{"id": "A", "paths": []any{}, "enabled": false, "limit": float64(2), "action": "open", "extra": 123}
	if out := tool.RunContent(ctx, good); out.Code != "ABORTED" || attempts != 0 {
		t.Fatal("canceled call reached the tool")
	}
	if out := tool.RunContent(context.Background(), good); out.Text != "ok" || attempts != 1 {
		t.Fatal("valid call rejected")
	}
}
