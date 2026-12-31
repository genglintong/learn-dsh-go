package harness

import (
	"encoding/json"
	"fmt"
	"math"
)

type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

type ToolFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type Tool struct {
	Definition ToolDefinition
	Run        func(map[string]any) (string, bool)
}

type ToolDefinition struct {
	Type     string     `json:"type"`
	Function ToolSchema `json:"function"`
}

type ToolSchema struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type Registry struct {
	tools      []Tool
	statusOnly bool
}

func NewRegistry(profile string, extensions ...Tool) (Registry, error) {
	r := Registry{tools: append(catalogTools(), extensions...)}
	switch profile {
	case "", "default":

	case "status-only":
		r.statusOnly = true
	default:
		return Registry{}, Code("invalid_config")
	}
	seen := make(map[string]bool, len(r.tools))
	for _, tool := range r.tools {
		name := tool.Definition.Function.Name
		if seen[name] {
			return Registry{}, Code("duplicate_tool")
		}
		seen[name] = true
	}
	return r, nil
}

func (r Registry) allowed(name string) bool {
	return !r.statusOnly || name == "catalog_status"
}

func (r Registry) Definitions() []ToolDefinition {
	var list []ToolDefinition
	for _, tool := range r.tools {
		if r.allowed(tool.Definition.Function.Name) {
			list = append(list, tool.Definition)
		}
	}
	return list
}

func definition(name, description string, properties map[string]any, required ...string) ToolDefinition {
	if properties == nil {
		properties = map[string]any{}
	}
	parameters := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		parameters["required"] = required
	}
	return ToolDefinition{Type: "function", Function: ToolSchema{name, description, parameters}}
}

func catalogTools() []Tool {
	return []Tool{
		{Definition: definition("catalog_status", "Read the catalog status", nil), Run: func(args map[string]any) (string, bool) {
			return "catalog:ok", len(args) == 0
		}},
		numberTool("catalog_total", "Calculate the total for quantity", "quantity",
			func(q int) string { return fmt.Sprintf("total:%d", q*7) }),
	}
}

func numberTool(name, description, field string, apply func(int) string) Tool {
	return Tool{Definition: definition(name, description, map[string]any{
		field: map[string]any{"type": "integer", "minimum": 1, "maximum": 100},
	}, field), Run: func(args map[string]any) (string, bool) {
		n, ok := args[field].(float64)
		if !ok || len(args) != 1 || n < 1 || n > 100 || math.Trunc(n) != n {
			return "", false
		}
		return apply(int(n)), true
	}}
}

func (r Registry) Dispatch(call ToolCall) (string, Code) {
	for _, tool := range r.tools {
		if call.Function.Name != tool.Definition.Function.Name {
			continue
		}
		if !r.allowed(call.Function.Name) {
			return "tool_denied", "tool_denied"
		}
		var args map[string]any
		if json.Unmarshal([]byte(call.Function.Arguments), &args) == nil && args != nil {
			if result, ok := tool.Run(args); ok {
				return result, ""
			}
		}
		return "invalid_arguments", "invalid_arguments"
	}
	return "unknown_tool", "unknown_tool"
}
