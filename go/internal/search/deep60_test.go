package search

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestDeep60OneSlotPerPass(t *testing.T) {
	fix := func(list []string) []string {
		for i, p := range list {
			list[i] = filepath.FromSlash(p)
		}
		return list
	}
	paths := fix([]string{"src/a/1", "src/a/2", "src/b/1", "src/README", "src/a/3", "src/b/2", "src/a/4"})
	before := slices.Clone(paths)
	for _, tc := range []struct {
		limit, shown int
		want         []string
	}{
		{2, 2, []string{"src/a/1", "src/b/1"}},
		{4, 3, []string{"src/a/1", "src/a/2", "src/b/1", "src/README"}},
		{6, 3, []string{"src/a/1", "src/a/2", "src/a/3", "src/b/1", "src/b/2", "src/README"}},
	} {
		p := Sample(paths, tc.limit, filepath.FromSlash("src/"))
		t.Logf("%d → %+v", tc.limit, p)
		if p.Shown != tc.shown || p.Groups != 3 || !slices.Equal(p.Paths, fix(tc.want)) || !slices.Equal(paths, before) {
			t.Errorf("want %+v", tc)
		}
	}
}
