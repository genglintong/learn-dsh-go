package learn

import "testing"

func Test66KeepEnds(t *testing.T) {
	for _, tc := range []struct {
		s    string
		n    int
		want Bookends
	}{
		{"abcd中😀efgh", 10, Bookends{"abcd", "efgh", 7}},
		{"abc😀xyz", 10, Bookends{"abc", "xyz", 4}},
		{"abc😀xyz", 11, Bookends{"abc😀xyz", "", 0}},
		{"abc😀xyz", 9, Bookends{"abc", "", 7}},
		{"A中", 0, Bookends{"", "", 4}},
		{"abcdef", 10, Bookends{"abcd", "ef", 0}},
	} {
		got := KeepEnds(tc.s, tc.n)
		t.Logf("预算 %d %q → %+v", tc.n, tc.s, got)
		if got != tc.want {
			t.Errorf("want %+v", tc.want)
		}
	}
}
