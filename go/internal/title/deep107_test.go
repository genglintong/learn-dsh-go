package title

import "testing"

func TestDeep107Fallback(t *testing.T) {
	for _, tc := range []struct {
		text         string
		words, limit int
		want         string
	}{
		{"\x1b]0;hidden\x07\x1b[31m铅笔\x1b[0m \u202e七元\t报价", 3, 12, "铅笔 七"},
		{"  alpha\tbeta\r\ngamma", 2, 40, "alpha beta"}, {"pencil\x1b]hidden", 2, 40, "pencil"},
		{"铅笔 七元", 2, 7, "铅笔"}, {"铅笔", 3, 1, ""}, {"😀价", 3, 4, "😀"}, {"\u2060\u200b", 2, 40, ""},
	} {
		if got := Fallback(tc.text, tc.words, tc.limit); got != tc.want {
			t.Fatalf("期望 %q，得到 %q", tc.want, got)
		}
	}
}
