package learn

import (
	"slices"
	"testing"
)

func Test124Chain(t *testing.T) {
	edges := map[int]int{0: 2, 2: 5}
	if path := FollowReplacements(0, edges); !slices.Equal(path, []int{2, 5}) {
		t.Fatal(path)
	}
	if path := FollowReplacements(3, edges); len(path) != 0 {
		t.Fatal(path)
	}
	edges[5] = 2
	if FollowReplacements(0, edges) != nil {
		t.Fatal("backward edge")
	}
}
