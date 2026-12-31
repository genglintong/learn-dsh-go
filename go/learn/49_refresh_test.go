package learn

import (
	"slices"
	"testing"
)

func Test49RollbackGroup(t *testing.T) {
	g := []RuleProbe{{"A", "v1", "v2", false}, {"B", "v1", "", true}, {"C", "", "v1", false}, {"D", "same", "same", false}}
	if got := ReviseGroup(g); len(got) != 0 {
		t.Fatalf("B 的状态未知时却发布 %q", got)
	}
	g[1].Unavailable = false
	got := ReviseGroup(g)
	if !slices.Equal(got, []Revision{{"A", "replace"}, {"B", "remove"}, {"C", "set"}}) {
		t.Fatalf("恢复可读后得到 %q", got)
	}
	t.Log(got)
}
