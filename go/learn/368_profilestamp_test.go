package learn

import (
	"slices"
	"testing"
)

func Test368Retry(t *testing.T) {
	edits := []ProfileEdit{{}, {}, {Patch: "p", Failed: true}, {Patch: "p"}, {Patch: "p"}, {Patch: "p", Manual: true}, {Bundles: "shop", Patch: "p"}}
	if got := RefreshDecisions(edits); !slices.Equal(got, []int{0, 2, 3, 5, 6}) {
		t.Error(got)
	}
}
