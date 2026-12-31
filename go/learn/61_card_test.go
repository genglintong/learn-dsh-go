package learn

import (
	"slices"
	"testing"
)

func Test61BoundCard(t *testing.T) {
	paths := []string{"货.go", "b.go", "c.go"}
	original := slices.Clone(paths)
	full := PathCard{"paths", paths, false, 3}
	for _, tc := range []struct {
		n, total, keep int
		cut            bool
	}{
		{1, 3, 1, true}, {full.Size() - 2, 3, 2, true}, {full.Size() - 1, 3, 3, true},
		{full.Size(), 3, 3, false}, {999, 8, 3, true},
	} {
		p := BoundCard(paths, tc.total, tc.n)
		t.Logf("limit=%d actual=%d → %+v", tc.n, p.Size(), p)
		if p.Truncated != tc.cut || p.Total != tc.total || p.Shape != "paths" || !slices.Equal(p.Paths, original[:tc.keep]) || !slices.Equal(paths, original) {
			t.Error("卡片不符或改写了正文数据")
		}
	}
}
