package learn

import (
	"slices"
	"testing"
)

func Test57GrepArgs(t *testing.T) {
	for _, tc := range []struct {
		pattern, filter, root string
		want                  []string
	}{
		{"-total", "*.{go,js}", "-dir here", []string{"--no-config", "--json", "--regexp=-total", "--glob=*.{go,js}", "--", "-dir here"}},
		{"func Total|return", "", "", []string{"--no-config", "--json", "--regexp=func Total|return"}},
		{" ", "", "pkg", []string{"--no-config", "--json", "--regexp= ", "--", "pkg"}},
		{"", "*.go", "", nil}, {"a", "*.go,*.js", "", nil}, {"a", "!*.go", "", nil}, {"a", "   ", "", nil},
	} {
		got, ok := GrepArgs(tc.pattern, tc.filter, tc.root)
		t.Logf("pattern=%q include=%q path=%q → %#v", tc.pattern, tc.filter, tc.root, got)
		if ok != (tc.want != nil) || !slices.Equal(got, tc.want) {
			t.Errorf("want %q, ok=%v", tc.want, ok)
		}
	}
}
