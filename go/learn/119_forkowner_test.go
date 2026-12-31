package learn

import (
	"testing"
)

func Test119Identity(t *testing.T) {
	for _, tc := range []struct {
		rows []string
		want int
	}{
		{[]string{"descriptor", "end", "inherit", "descriptor"}, 3},
		{[]string{"descriptor", "end", "inherit", "descriptor", "end", "inherit", "descriptor"}, 6},
		{[]string{"descriptor", "end", "resume", "descriptor"}, -1},
		{[]string{"end", "inherit", "descriptor", "descriptor"}, -1},
		{[]string{"descriptor", "end", "resume"}, 0},
		{[]string{"end", "inherit"}, -1},
	} {
		if got := BranchIdentity(tc.rows); got != tc.want {
			t.Fatal(tc.rows, "得到", got, "预期", tc.want)
		}
	}
}
