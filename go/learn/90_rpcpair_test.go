package learn

import (
	"slices"
	"testing"
)

func Test90Waiters(t *testing.T) {
	req := []int{41, 42, 43}
	got := MatchReplies(req, []RPCReply{{42, "ruler"}, {0, "catalog changed"}, {42, "again"}, {40, "stale"}, {41, "pencil"}})
	if !slices.Equal(got, []RPCReply{{41, "pencil"}, {42, "ruler"}, {}}) {
		t.Errorf("want exactly one result per requested ID in request order, got %v", got)
	}
}
