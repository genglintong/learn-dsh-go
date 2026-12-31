package learn

import (
	"testing"
)

func Test114Budget(t *testing.T) {
	zero, one, two, managed := 0, 1, 2, -1
	for _, tc := range []struct {
		depth        int
		shared, tool *int
		allow        bool
	}{
		{0, nil, nil, true}, {1, nil, nil, false}, {0, &zero, nil, false}, {1, &one, &two, true}, {2, &two, nil, false}, {3, &zero, &managed, true}, {0, &two, &zero, false},
	} {
		n, allow := NextDepth(tc.depth, tc.shared, tc.tool)
		if n != tc.depth+1 || allow != tc.allow {
			t.Fatalf("父级 %d，下一层 %d，准入 %v", tc.depth, n, allow)
		}
	}
}
