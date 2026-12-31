package cart

import (
	"context"
	"strconv"
	"sync"

	"dsh-lesson/harness"
)

// One ledger per Quote. quantity is immutable. A key in unit reserves a
// lookup, zero means pending or failed, a positive value is verified.
type ledger struct {
	quantity map[string]int
	mu       sync.Mutex
	unit     map[string]int
}

func (l *ledger) reserve(sku string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, seen := l.unit[sku]; seen || l.quantity[sku] == 0 {
		return false
	}
	l.unit[sku] = 0
	return true
}

func (l *ledger) tool(fetch Price) harness.Tool {
	return harness.Tool{
		Definition: harness.ToolDefinition{Type: "function", Function: harness.ToolSchema{
			Name:        "unit_price",
			Description: "Look up the unit price in cents of one item in the order.",
			Parameters: map[string]any{
				"type":                 "object",
				"properties":           map[string]any{"sku": map[string]any{"type": "string"}},
				"required":             []string{"sku"},
				"additionalProperties": false,
			},
		}},
		ConcurrencySafe: func(any) bool { return true },
		RunContent: func(ctx context.Context, args map[string]any) harness.ToolOutput {
			sku, ok := args["sku"].(string)
			if !ok || len(args) != 1 || !l.reserve(sku) {
				return harness.ToolOutput{Code: "invalid_arguments", Text: "invalid_arguments"}
			}
			// Do not hold mu across IO. The other SKU can be read at the same time.
			unit, err := fetch(ctx, sku)
			if err != nil || unit < 1 || unit > 1_000_000 {
				return harness.ToolOutput{Code: "price_unavailable", Text: "price_unavailable"}
			}
			l.mu.Lock()
			l.unit[sku] = unit
			l.mu.Unlock()
			return harness.ToolOutput{Text: strconv.Itoa(unit)}
		},
	}
}
