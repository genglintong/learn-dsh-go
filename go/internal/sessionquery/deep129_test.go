package sessionquery

import (
	"slices"
	"testing"
)

func TestDeep129Rank(t *testing.T) {
	a := []candidate{
		{id: "b", score: 1, size: 7, time: 5, seq: 2}, {id: "b", score: 1, size: 7, time: 5, seq: 3},
		{id: "a", score: 2, size: 8, time: 1, seq: 1}, {id: "c", score: 1, size: 7, time: 5, seq: 4},
		{id: "d", score: 1, size: 6, time: 1, seq: 5}, {id: "e", score: 1, size: 7, time: 6, seq: 6}}
	all := rank(slices.Clone(a), false)
	if len(all) != 6 || all[3].seq != 3 || all[4].seq != 2 {
		t.Fatal("event order", all)
	}
	groups := rank(a, true)
	if len(groups) != 5 {
		t.Fatal("expected one best hit per session")
	}
	for i, id := range []string{"a", "d", "e", "b", "c"} {
		if groups[i].id != id {
			t.Fatal(groups)
		}
	}
}
