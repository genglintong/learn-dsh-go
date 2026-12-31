package mcp

import (
	"strings"
	"testing"
)

func TestDeep95RejectPrettyTextWithInvalidData(t *testing.T) {
	check, err := outputCheck(fields{"type": "object", "properties": fields{"quantity": fields{"type": "integer"}}, "required": []any{"quantity"}})
	if err != nil {
		t.Fatal(err)
	}
	tool := remoteTool{raw: "lookup", check: check}
	result := fields{"content": []any{fields{"type": "text", "text": "amount=7"}}}
	if out := tool.project(result); out.Code != "MCP_INVALID_RESULT" {
		t.Fatal("missing structured content")
	}
	result["structuredContent"] = fields{"quantity": "1"}
	if out := tool.project(result); out.Code != "MCP_INVALID_RESULT" || !strings.Contains(out.Text, "data/quantity must be integer") {
		t.Fatal("invalid field")
	}
	result["isError"] = true
	if out := tool.project(result); out.Code != "MCP_TOOL_ERROR" {
		t.Fatal("business error was hidden")
	}
	result["isError"] = false
	result["structuredContent"] = fields{"quantity": float64(1)}
	if out := tool.project(result); out.Text != "amount=7" || out.Code != "" {
		t.Fatal("valid output rejected")
	}
}
