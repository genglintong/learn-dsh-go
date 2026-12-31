package learn

import (
	"slices"
	"testing"
)

func Test144Slots(t *testing.T) {
	rows := []ExportEvent{{"call", "a", ""}, {"call", "b", ""}, {"result", "b", "6"}, {"result", "a", "7"}, {"call", "c", ""}, {"start", "", ""}, {"result", "c", "bad"}}
	if got := ResultOrder(rows); !slices.Equal(got, []string{"7", "6", "pending", "unknown"}) {
		t.Fatal(got)
	}
}
