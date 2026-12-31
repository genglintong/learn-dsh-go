package learn

import (
	"testing"
)

func Test95SchemaIsNotPrettyText(t *testing.T) {
	for _, sample := range []struct {
		r    Receipt
		code string
	}{
		{Receipt{Text: "amount=7"}, "ok"},
		{Receipt{HasSchema: true, Text: "amount=7"}, "MCP_INVALID_RESULT"},
		{Receipt{HasSchema: true, Data: map[string]any{"total": float64(7)}}, "ok"},
		{Receipt{HasSchema: true, Data: map[string]any{"total": "7"}}, "MCP_INVALID_RESULT"},
		{Receipt{HasSchema: true, Data: map[string]any{"total": 7.5}}, "MCP_INVALID_RESULT"},
		{Receipt{HasSchema: true, BusinessError: true}, "MCP_TOOL_ERROR"},
		{Receipt{HasSchema: true, RequestFailed: true}, "MCP_REQUEST_FAILED"},
	} {
		if code := CheckReceipt(sample.r); code != sample.code {
			t.Errorf("got %q, want %q", code, sample.code)
		}
	}
}
