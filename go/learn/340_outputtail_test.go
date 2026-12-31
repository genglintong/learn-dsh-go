package learn

import (
	"testing"
)

func Test340Tail(t *testing.T) {
	for _, q := range []struct {
		n    int
		want string
		cut  bool
	}{{4, "cdef", true}, {6, "abcdef", false}, {0, "", true}} {
		b, cut := LogSuffix(q.n, "ab", "cde", "f")
		if string(b) != q.want || cut != q.cut {
			t.Fatal("按字节保留尾部")
		}
	}
}
