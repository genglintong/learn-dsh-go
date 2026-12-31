package learn

import (
	"testing"
)

func Test109AcceptCaption(t *testing.T) {
	for _, tc := range []struct {
		finish, line string
		tool         bool
		want         string
	}{
		{"stop", " \r\n **铅笔报价**\n理由", false, "铅笔报价"}, {"stop", "**甲** 和 **乙**", false, "**甲** 和 **乙**"},
		{"stop", " ** 甲 **", false, "** 甲 **"}, {"stop", " \n", false, "原题"}, {"max-tokens", "半个", false, "原题"},
		{"tool-calls", "假装有文字", false, "原题"}, {"stop", "标题", true, "原题"},
	} {
		if got := AcceptCaption("原题", tc.finish, tc.line, tc.tool); got != tc.want {
			t.Fatalf("%s 期望 %q，得到 %q", tc.finish, tc.want, got)
		}
	}
}
