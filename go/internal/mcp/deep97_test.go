package mcp

import (
	"context"
	"testing"
	"time"
)

func TestDeep97OneReplacementOnly(t *testing.T) {
	next := &generation{tools: map[string]remoteTool{"a": {raw: "a", public: "new"}}}
	c := &client{replaced: make(chan struct{}), replacement: next}
	close(c.replaced)
	ctx, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()
	if current, result, ok := retryTarget(ctx, c, "a"); !ok || current != next || result.public != "new" {
		t.Fatal("did not bind the replacement")
	}
	if _, _, ok := retryTarget(ctx, c, "gone"); ok {
		t.Fatal("resurrected a withdrawn tool")
	}
	stop()
	if _, _, ok := retryTarget(ctx, c, "a"); ok {
		t.Fatal("retried after cancellation")
	}
}
