package learn

import (
	"slices"
	"testing"
)

func Test121Order(t *testing.T) {
	b := ReadBoundary{Turn: true, Step: true, PendingCalls: []bool{true, false}}
	if out := ClosingEvents(b); !slices.Equal(out, []string{"outcome-unknown", "not-started", "step/end", "turn/end"}) {
		t.Fatal(out)
	}
	b.Live = true
	if out := ClosingEvents(b); len(out) != 0 {
		t.Fatal(out)
	}
	if !slices.Equal(ClosingEvents(ReadBoundary{Turn: true}), []string{"turn/end"}) {
		t.Fatal("an open turn without a step still needs an end")
	}
	if len(ClosingEvents(ReadBoundary{})) != 0 {
		t.Fatal("closed")
	}
}
