package learn

import (
	"slices"
	"testing"
)

func Test48PositiveEvidence(t *testing.T) {
	calls := []FileUse{
		{Tool: "read", Path: "bad/no", Failed: true}, {Tool: "edit", Path: "stop/b", Aborted: true},
		{Tool: "apply_patch", Path: "skip/file"}, {Tool: "read", Path: "../foreign/a"}, {Tool: "read", Path: "root.txt"},
		{Tool: "read", Path: "lib/db/a"}, {Tool: "edit", Path: "/proj/lib/cache/a"}, {Tool: "write", Path: "lib/db/b"},
	}
	got := BelowCWD("/proj", calls)
	if !slices.Equal(got, []string{"lib", "lib/db", "lib/cache"}) {
		t.Fatalf("下轮复查目录 %q", got)
	}
	t.Log(got)
}
