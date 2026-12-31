package learn

import (
	"slices"
	"testing"
)

func Test64ExpiredFiles(t *testing.T) {
	input := []SavedEntry{{"old", true, true, 3}, {"edge", true, true, 5}, {"new", true, true, 9}, {"alias", false, true, 2}, {"note", true, false, 1}}
	for _, tc := range []struct {
		trusted bool
		cutoff  int64
		want    []string
	}{
		{true, 5, []string{"old"}}, {false, 5, nil}, {true, 6, []string{"old", "edge"}}, {true, 3, nil},
	} {
		got := ExpiredFiles(tc.trusted, tc.cutoff, input)
		t.Logf("可信目录=%t 早于 %d → %v", tc.trusted, tc.cutoff, got)
		if !slices.Equal(got, tc.want) {
			t.Errorf("want %v", tc.want)
		}
	}
}
