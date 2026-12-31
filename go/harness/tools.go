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
	Name string
	Run  func(map[string]any) (string, bool)
}

func catalogTools() []Tool {
	return []Tool{
		{Name: "catalog_status", Run: func(args map[string]any) (string, bool) {
			return "catalog:ok", len(args) == 0
		}},
		{Name: "catalog_total", Run: func(args map[string]any) (string, bool) {
			q, ok := args["quantity"].(float64)
			if !ok || len(args) != 1 || q < 1 || q > 100 || math.Trunc(q) != q {
				return "", false
			}
			return fmt.Sprintf("total:%d", int(q)*7), true
		}},
	}
}

func dispatch(call ToolCall) (string, Code) {
	for _, tool := range catalogTools() {
		if call.Function.Name != tool.Name {
			continue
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
