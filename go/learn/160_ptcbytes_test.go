package learn

import (
	"testing"
)

func Test160Bytes(t *testing.T) {
	for _, tc := range []struct {
		s    string
		n    int
		want string
	}{
		{"abc", 7, "abc"}, {"中文", 9, "中"}, {"中\n文", 9, "中\n"}, {"\x00x", 10, "\x00"}, {"😀a", 7, ""}, {"7\"x", 6, "7"}, {"hi", 3, ""},
	} {
		if got := InspectPrefix(tc.s, tc.n); got != tc.want {
			t.Fatalf("%q -> %q", tc.s, got)
		}
	}
}
