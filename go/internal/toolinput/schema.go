// Package toolinput derives the public tool schema and ordered argument
// checks from one declaration. Domain checks still belong to each tool.
package toolinput

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/wiretext"
)

type Field struct {
	Name        string
	Kind        string // string, integer, number, boolean or strings
	Description string
	Required    bool
	Choices     []string
}

type Spec struct {
	Name, Description string
	Fields            []Field
	Parallel          bool
}

func (s Spec) Definition() harness.ToolDefinition {
	props := map[string]any{}
	var required []string
	for _, f := range s.Fields {
		p := map[string]any{"type": f.Kind, "description": f.Description}
		if f.Kind == "strings" {
			p["type"] = "array"
			p["items"] = map[string]string{"type": "string"}
		}
		if len(f.Choices) > 0 {
			p["enum"] = f.Choices
		}
		if f.Required {
			required = append(required, f.Name)
		}
		props[f.Name] = p
	}
	params := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		params["required"] = required
	}
	return harness.ToolDefinition{Type: "function", Function: harness.ToolSchema{Name: s.Name, Description: s.Description, Parameters: params}}
}

func Invalid(message string) harness.ToolOutput {
	return harness.ToolOutput{Code: "INVALID_ARGS", Text: "Error: invalid arguments: " + message, ErrorName: "ToolArgsError", OmitErrorReason: true}
}

// Top-level extras are ignored by the native adapter. Validate known
// arguments in declaration order, reporting missing required fields first.
func (s Spec) Issues(input map[string]any) string {
	var issues []string
	for _, f := range s.Fields {
		if _, ok := input[f.Name]; !ok && f.Required {
			issues = append(issues, fmt.Sprintf("missing required property %q", f.Name))
		}
	}
	for _, f := range s.Fields {
		value, present := input[f.Name]
		if !present {
			continue
		}
		var good bool
		expected := "a " + f.Kind
		switch f.Kind {
		case "string":
			v, ok := value.(string)
			good = ok
			if ok && len(f.Choices) > 0 && !slices.Contains(f.Choices, v) {
				issues = append(issues, fmt.Sprintf("%q must be one of %s", f.Name, wiretext.JSON(f.Choices)))
			}
		case "integer", "number":
			n, ok := value.(float64)
			good = ok
			if f.Kind == "integer" {
				expected = "an integer"
				good = good && n == math.Trunc(n)
			}
		case "boolean":
			_, good = value.(bool)
		case "strings":
			expected = "an array"
			list, ok := value.([]any)
			good = ok
			for i, x := range list {
				if _, ok := x.(string); !ok {
					issues = append(issues, fmt.Sprintf("\"%s[%d]\" must be a string", f.Name, i))
				}
			}
		}
		if !good {
			issues = append(issues, fmt.Sprintf("%q must be %s", f.Name, expected))
		}
	}
	return strings.Join(issues, "; ")
}

func (s Spec) Tool(run func(context.Context, map[string]any) harness.ToolOutput) harness.Tool {
	t := harness.Tool{Definition: s.Definition(), RunContent: func(ctx context.Context, in map[string]any) harness.ToolOutput {
		if issues := s.Issues(in); issues != "" {
			return Invalid(issues)
		}
		if ctx.Err() != nil {
			return harness.ToolOutput{Text: "Error: tool call aborted", Code: "ABORTED"}
		}
		return run(ctx, in)
	}}
	if s.Parallel {
		t.ConcurrencySafe = func(any) bool { return true }
	}
	return t
}
