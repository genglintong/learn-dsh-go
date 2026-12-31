package learn

import (
	"testing"
)

func Test151Commit(t *testing.T) {
	for _, s := range []struct {
		missing, started, verified, cancel bool
		want                               string
	}{
		{true, false, false, false, "manifest"}, {false, true, true, false, "publish"}, {false, true, true, true, "abort"},
		{true, true, false, false, "abort"}, {false, true, false, false, "abort"}, {false, false, true, false, "publish"},
	} {
		if got := ArchiveDecision(s.missing, s.started, s.verified, s.cancel); got != s.want {
			t.Fatal(s, got)
		}
	}
}
