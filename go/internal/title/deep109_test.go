package title

import "testing"

func TestDeep109Parse(t *testing.T) {
	for _, tc := range []struct {
		line  string
		limit int
		want  string
	}{
		{" \r\n  ***铅笔报价***  \n解释", 11, "铅笔报"}, {"**甲** 与 **乙**", 40, "**甲** 与 **乙**"},
		{"*甲*", 40, "甲"}, {"**甲 * 乙**", 40, "甲 * 乙"}, {"** 甲 **", 40, "** 甲 **"},
		{"\u200b\n不能跳到这里", 40, ""}, {"\x1b[31m价格\x1b[0m", 40, "价格"}, {" ", 40, ""},
	} {
		if got := Parse(tc.line, tc.limit); got != tc.want {
			t.Fatalf("期望 %q，得到 %q", tc.want, got)
		}
	}
}
