package learn

import "math"

type Receipt struct {
	RequestFailed, BusinessError, HasSchema bool
	Text                                    string
	Data                                    map[string]any
}

// In this example the advertised output requires one integer total.
func CheckReceipt(r Receipt) string {
	if r.RequestFailed {
		return "MCP_REQUEST_FAILED"
	}
	if r.BusinessError {
		return "MCP_TOOL_ERROR"
	}
	if !r.HasSchema {
		return "ok"
	}
	total, number := r.Data["total"].(float64)
	if !number || math.Trunc(total) != total {
		return "MCP_INVALID_RESULT"
	}
	return "ok"
}
