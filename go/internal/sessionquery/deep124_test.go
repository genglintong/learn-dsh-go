package sessionquery

import (
	"slices"
	"testing"
)

func TestDeep124DirectEdges(t *testing.T) {
	f := &Projection{Records: make([]Object, 6), Next: map[int]int{0: 2, 2: 5}, Derived: map[int][]int{0: {2, 4}}, Sources: map[int][]int{5: {2}}, Removed: map[int][]int{5: {2}}}
	v := f.Trace(Object{"id": "a"}, 0)
	if v["replacedBy"] != 2 || !slices.Equal(v["replacementChain"].([]int), []int{2, 5}) || !slices.Equal(v["derivedEventSeqs"].([]int), []int{2, 4}) {
		t.Fatal(v)
	}
	w := f.Trace(Object{}, 5)
	if _, exists := w["replacedBy"]; exists || len(w["replacementChain"].([]int)) != 0 || !slices.Equal(w["sourceEventSeqs"].([]int), []int{2}) {
		t.Fatal(w)
	}
}
