package learn

import (
	"slices"
	"testing"
)

func Test170Next(t *testing.T) {
	prior := []int{0, 0}
	next := AdvanceLane(prior, []int{1, 1, 4, -1})
	if !slices.Equal(next, []int{0, 2}) || !slices.Equal(prior, []int{0, 0}) {
		t.Fatal(prior, next)
	}
	if more := AdvanceLane(next, []int{0}); !slices.Equal(more, []int{1, 2}) {
		t.Fatal(more)
	}
}
