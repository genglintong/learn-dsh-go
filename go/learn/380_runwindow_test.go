package learn

import (
	"slices"
	"testing"
)

func Test380Window(t *testing.T) {
	events := []RunFrame{{2, "cart", "start"}, {3, "cart", "end"}, {4, "worker", "start"}, {5, "cart", "sync"}, {6, "cart", "start"}, {7, "worker", "done"}, {8, "cart", "end"}}
	if got := RunWindow("cart", 3, events); !slices.Equal(got, []string{"start", "end"}) {
		t.Error(got)
	}
	if got := RunWindow("cart", 7, events); len(got) != 0 {
		t.Error(got)
	}
}
