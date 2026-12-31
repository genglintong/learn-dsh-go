package learn

import (
	"slices"
	"testing"
)

func Test103Ranks(t *testing.T) {
	for _, tt := range []struct {
		groups [][]string
		limit  int
		want   []string
		cut    bool
	}{
		{[][]string{{"A", "B"}, {"C", "D"}}, 3, []string{"A", "C", "B"}, true},
		{[][]string{{"A", "B"}, {"A"}}, 2, []string{"A", "B"}, false},
		{[][]string{{"A", "B"}, {"C", "A"}}, 3, []string{"A", "C", "B"}, false},
		{[][]string{nil, {"C"}}, 1, []string{"C"}, false},
	} {
		links, cut := InterleaveLinks(tt.groups, tt.limit)
		if cut != tt.cut || !slices.Equal(links, tt.want) {
			t.Errorf("分组 %v 得到 %v，截断 %v，希望 %v，截断 %v", tt.groups, links, cut, tt.want, tt.cut)
		}
	}
}
