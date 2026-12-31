package learn

import (
	"slices"
	"testing"
)

func Test370Prefix(t *testing.T) {
	order := []string{"stock", "cart", "bill"}
	for i, name := range order {
		ran, undo := AttemptSwaps(order, name)
		if !slices.Equal(ran, order[:i]) || !slices.Equal(undo, order[:i+1]) {
			t.Error(name, ran, undo)
		}
	}
	if got, undo := AttemptSwaps(order, ""); !slices.Equal(got, order) || len(undo) != 0 {
		t.Error(got, undo)
	}
}
