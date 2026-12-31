package skills

import (
	"context"
	"fmt"

	"dsh-lesson/harness"
)

func badInput(reason string) harness.ToolOutput {
	return harness.ToolOutput{Code: "INVALID_ARGS", ErrorName: "ToolArgsError", Text: "Error: invalid arguments: " + reason, OmitErrorReason: true}
}

func (r *Registry) Tool(cwd func() string) harness.Tool {
	definition := harness.ToolDefinition{Type: "function", Function: harness.ToolSchema{
		Name: "skill", Description: "Load the full instructions for a skill. Call it before acting on a task that names or clearly matches a skill in the session skill catalog.",
		Parameters: map[string]any{
			"type": "object", "properties": map[string]any{"name": map[string]any{"type": "string", "description": "The exact skill name from the available skills list."}},
			"required": []string{"name"},
		},
	}}
	return harness.Tool{Definition: definition, RunContent: func(ctx context.Context, args map[string]any) harness.ToolOutput {
		raw, present := args["name"]
		if !present {
			return badInput("missing required property \"name\"")
		}
		name, ok := raw.(string)
		if !ok {
			return badInput("\"name\" must be a string")
		}
		if !skillName.MatchString(name) {
			return badInput(fmt.Sprintf("invalid skill name \"%s\"", name))
		}
		s, err := r.Snapshot(ctx, cwd())
		if err != nil {
			return harness.ToolOutput{Code: harness.ToolAborted}
		}
		d, code := r.Load(ctx, s, name, true)
		if code != "" {
			reason := "unknown or no longer available"
			if code == Forbidden {
				reason = "not available for model invocation"
			}
			return harness.ToolOutput{Code: harness.Code(code), ErrorName: "SkillError", OmitErrorReason: true, Text: fmt.Sprintf("Error: skill \"%s\" is %s", name, reason)}
		}
		return harness.ToolOutput{Text: d.Text()}
	}}
}
