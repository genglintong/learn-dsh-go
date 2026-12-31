package mcp

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"

	"dsh-lesson/harness"
)

// The shop accepts exactly one operation. Counting at the wire gives us
// evidence independent of the SDK's success or error message.
type labelPrinter struct {
	prints       atomic.Int32
	onFirstPrint func()
}

func (p *labelPrinter) exchange(_ context.Context, r request) (fields, error) {
	if r.Method != "tools/call" || r.Params["name"] != "label" {
		return nil, errInvalid
	}
	n := p.prints.Add(1)
	if n == 1 && p.onFirstPrint != nil {
		p.onFirstPrint()
	}
	return fields{"content": []any{fields{"type": "text", "text": fmt.Sprintf("label #%d", n)}}}, nil
}
func (*labelPrinter) close() {}

func labelListing(c *client) *generation {
	label := remoteTool{raw: "label", public: PublicName("shop", "label"), description: "Print a label", schema: fields{"type": "object"}}
	return &generation{client: c, tools: map[string]remoteTool{"label": label}}
}

// Start with the same public name, schema and connection. Move only the
// instant at which the listing is replaced, or the decision at the gate.
func TestShopListingBoundary(t *testing.T) {
	for _, ex := range []struct {
		when    string
		blocked bool
		code    harness.Code
		sent    int32
	}{
		{"没有换表", false, "", 1},
		{"模型回复前", false, "UNKNOWN_TOOL", 0},
		{"等待审批时", false, "UNKNOWN_TOOL", 0},
		{"模型回复前", true, "HOOK_DENIED", 0},
		{"调用发出后", false, "", 1},
	} {
		title := ex.when
		if ex.blocked {
			title += "并拒绝"
		}
		t.Run(title, func(t *testing.T) {
			printer := &labelPrinter{}
			c := &client{wire: printer}
			shop := &server{cfg: Config{Name: "shop", Timeout: 1000}}
			host := &Host{servers: []*server{shop}}
			shop.publish(labelListing(c))
			offer := func() harness.Registry {
				reg, err := harness.NewSDKRegistry("", host.Tools("shopper")...)
				if err != nil {
					t.Fatal(err)
				}
				return reg
			}
			first := offer()
			name := first.Definitions()[0].Function.Name
			call := harness.ToolCall{ID: "ticket", Function: harness.ToolFunction{Name: name, Arguments: "{}"}}
			replace := func() { shop.publish(labelListing(c)) }
			if ex.when == "模型回复前" {
				replace()
			}
			if ex.when == "调用发出后" {
				printer.onFirstPrint = replace
			}
			var reviews int
			gate := func(context.Context, harness.ToolCall, fields) (*harness.ToolOutput, error) {
				reviews++
				if ex.when == "等待审批时" {
					replace()
				}
				if ex.blocked {
					return &harness.ToolOutput{Code: "HOOK_DENIED", Text: "policy denied"}, nil
				}
				return nil, nil
			}
			var outcomes []harness.ToolOutput
			err := first.RunSubcalls(t.Context(), []harness.ToolCall{call}, 1,
				func(harness.ToolCall) error { return nil },
				func(_ harness.ToolCall, o harness.ToolOutput) error { outcomes = append(outcomes, o); return nil }, gate)
			if err != nil || len(outcomes) != 1 || reviews != 1 {
				t.Fatalf("dispatch error=%v results=%d policy=%d", err, len(outcomes), reviews)
			}
			result := outcomes[0]
			count := printer.prints.Load()
			if result.Code != ex.code || count != ex.sent {
				t.Fatalf("code=%s prints=%d", result.Code, count)
			}
			if ex.code == "" && result.Text != "label #1" {
				t.Fatalf("first receipt: %s", result.Text)
			}
			if ex.code == "UNKNOWN_TOOL" && result.ErrorName != "ToolNotFoundError" {
				t.Fatalf("error class=%s", result.ErrorName)
			}

			// A fresh request receives the latest listing. Its serial number also
			// proves whether the first request really reached the printer.
			next, code := offer().Dispatch(call)
			if code != "" || next != fmt.Sprintf("label #%d", count+1) {
				t.Fatalf("next=%s code=%s", next, code)
			}
			status := string(result.Code)
			if status == "" {
				status = result.Text
			}
			t.Logf("策略检查 %d → 首次回执 %s → 已打印 %d → 下次 %s", reviews, status, count, next)
		})
	}
}
