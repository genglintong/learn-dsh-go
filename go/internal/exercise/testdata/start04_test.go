package proof

import (
	"context"
	"testing"

	"dsh-lesson/learn"
)

func TestProof04(t *testing.T) {
	// Start with a model double that needs no tools. Add counterexamples.
	model := learn.ModelFunc(func(context.Context, []learn.Message) (learn.Message, error) {
		return learn.Message{Role: "assistant", Text: "ok"}, nil
	})
	out, err := learn.Loop(t.Context(), model, learn.Catalog, nil, "status", 2)
	if err != nil || len(out) != 2 || out[1].Text != "ok" {
		t.Fatal("普通回答应包含提问与答复")
	}
}
