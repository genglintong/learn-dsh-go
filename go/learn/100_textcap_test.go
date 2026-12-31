package learn

import (
	"testing"
	"unicode/utf8"
)

func Test100Budget(t *testing.T) {
	const text = "单价🌕七元"
	for _, tt := range []struct {
		limit int
		want  string
		cut   bool
	}{
		{0, "", true}, {2, "单价", true}, {3, "单价", true}, {4, "单价🌕", true}, {5, "单价🌕七", true}, {6, text, false}, {7, text, false},
	} {
		prefix, cut := WebPrefix(text, tt.limit)
		if prefix != tt.want || cut != tt.cut || !utf8.ValidString(prefix) {
			t.Errorf("预算 %d，得到 %q 截断 %v，想要 %q 截断 %v", tt.limit, prefix, cut, tt.want, tt.cut)
		}
	}
}
