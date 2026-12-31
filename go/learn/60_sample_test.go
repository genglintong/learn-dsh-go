package learn

import (
	"slices"
	"testing"
)

func Test60SpreadPaths(t *testing.T) {
	paths := []string{"a/1", "a/2", "b/1", "a/3", "README", "b/2"}
	for _, tc := range []struct {
		limit int
		want  []string
	}{
		{0, nil}, {2, []string{"a/1", "b/1"}}, {3, []string{"a/1", "b/1", "README"}},
		{4, []string{"a/1", "a/2", "b/1", "README"}}, {5, []string{"a/1", "a/2", "b/1", "b/2", "README"}},
		{6, paths}, {10, paths},
	} {
		got := SpreadPaths(paths, tc.limit)
		t.Logf("limit=%d → %v", tc.limit, got)
		if !slices.Equal(got, tc.want) {
			t.Errorf("want %q", tc.want)
		}
	}
}
