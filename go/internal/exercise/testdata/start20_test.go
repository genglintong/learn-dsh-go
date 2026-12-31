package proof

import (
	"testing"

	"dsh-lesson/harness"
	"dsh-lesson/learn"
)

func TestProof20(t *testing.T) {
	started := []harness.Activation{{Kind: "activation", Name: "a"}}
	in := make(chan harness.Settlement, 1)
	in <- harness.NewSettlement("a", "ok", nil)
	close(in)
	// Add a second sender, then challenge delivery with malformed sequences.
	got := 0
	err := learn.Deliver(t.Context(), started, in, func(harness.Settlement) error { got++; return nil })
	if err != nil || got != 1 {
		t.Fatal("应当交付一次")
	}
}
