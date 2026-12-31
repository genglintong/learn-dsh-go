// Package cart is the independent Go project. The host verifies a candidate
// quote using only the order and the results of its own read-only lookups.
package cart

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"dsh-lesson/harness"
)

type Line struct {
	SKU      string `json:"sku"`
	Quantity int    `json:"quantity"`
}

// Price returns a unit price in cents. Two distinct lookups may overlap.
type Price func(context.Context, string) (int, error)

var (
	ErrCart       = errors.New("invalid cart")
	ErrUnverified = errors.New("unverified quote")
)

// Quote returns zero and an error unless all checks succeed.
func Quote(ctx context.Context, model harness.Model, lines []Line, fetch Price) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if len(lines) != 2 {
		return 0, ErrCart
	}
	qty := make(map[string]int, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line.SKU) == "" || qty[line.SKU] != 0 || line.Quantity < 1 || line.Quantity > 100 {
			return 0, ErrCart
		}
		qty[line.SKU] = line.Quantity
	}
	prompt, err := json.Marshal(lines)
	if err != nil {
		return 0, err
	}
	evidence := &ledger{quantity: qty, unit: make(map[string]int)}
	registry, err := harness.NewSDKRegistry("", evidence.tool(fetch))
	if err != nil {
		return 0, err
	}
	app := harness.App{Model: model, Registry: registry, Rounds: 2, MaxParallelToolCalls: 2}
	out, err := app.RunSDKObserved(ctx, string(prompt), "cart", harness.SDKTurn{})
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if err != nil {
		return 0, err
	}

	// A third (unregistered) call can fail without ever entering our tool.
	completed := 0
	for _, event := range out.Events {
		if event.Type == "tool.result" {
			if event.Tool != "unit_price" || event.Code != "" {
				return 0, ErrUnverified
			}
			completed++
		}
	}
	if completed != len(qty) {
		return 0, ErrUnverified
	}
	// All tool goroutines have handed their results back to the coordinator.
	total := 0
	for sku, count := range qty {
		unit := evidence.unit[sku]
		if unit == 0 {
			return 0, ErrUnverified
		}
		total += count * unit
	}
	if out.Text != "total:"+strconv.Itoa(total) {
		return 0, ErrUnverified
	}
	return total, nil
}
