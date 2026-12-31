package learn

import (
	"testing"
)

func Test107ShortTitle(t *testing.T) {
	for _, tc := range []struct {
		input        string
		words, limit int
		want         string
	}{
		{" 铅笔\t七元\n报价 ", 3, 12, "铅笔 七"}, {"铅笔 七元", 2, 7, "铅笔"},
		{"铅笔", 2, 1, ""}, {"one  two three", 2, 99, "one two"}, {"", 3, 12, ""}, {"hi", 0, 1, ""},
	} {
		if got := ShortTitle(tc.input, tc.words, tc.limit); got != tc.want {
			t.Fatalf("%q 预算 %d 期望 %q，得到 %q", tc.input, tc.limit, tc.want, got)
		}
	}
}
