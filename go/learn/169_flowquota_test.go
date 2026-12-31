package learn

import (
	"slices"
	"testing"
)

func Test169Quota(t *testing.T) {
	for limit, want := range map[int][]int{0: {0, 0, 0, 0}, 1: {0, 1, 0, 0}, 2: {0, 1, 2, 0}} {
		if got := MemberNumbers([]bool{false, true, true, false}, limit); !slices.Equal(got, want) {
			t.Fatal(got)
		}
	}
}
