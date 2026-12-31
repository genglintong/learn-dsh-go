package learn

import (
	"slices"
	"testing"
)

func Test365Cycle(t *testing.T) {
	deps := map[string][]string{"a": {"b", "d", "f"}, "b": {"c"}, "c": {"a"}, "d": {"e"}, "e": {"d"}}
	if got := LinkedCycle("a", deps); !slices.Equal(got, []string{"a", "c", "b"}) {
		t.Error(got)
	}
	if got := LinkedCycle("f", deps); !slices.Equal(got, []string{"f"}) {
		t.Error(got)
	}
}
