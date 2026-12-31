package progress

import (
	"strings"
	"testing"
)

func TestDeep71Excerpt(t *testing.T) {
	items := []Item{{strings.Repeat("omitted", 40), Completed}, {"ok", Completed}, {"🚙", Pending}, {"next", Pending}, {strings.Repeat("after", 30), Active}}
	expected := func(lines ...string) string {
		return strings.Join(append(append([]string{prefix}, lines...), omitted, suffix), "\n")
	}
	a, b, c := `2. [completed] "ok"`, `3. [pending] "🚙"`, `4. [pending] "next"`
	want := expected(a, b, c)
	for _, tc := range []struct {
		cap  int
		want string
	}{
		{MinimumChars, expected()}, {units(expected(b)), expected(b)},
		{units(want) - 1, expected(a, b)}, {units(want), want},
	} {
		got := Excerpt(items, tc.cap)
		t.Logf("上限 %d → %d 单元", tc.cap, units(got))
		if got != tc.want || units(got) > tc.cap {
			t.Errorf("没有按原行号保留连续区间")
		}
	}
	single := []Item{{"a\nb", Active}}
	all := prefix + "\n" + `1. [in_progress] "a\nb"` + "\n" + suffix
	if got := Excerpt(single, MinimumChars); got != all {
		t.Error("完整列表能放下时无需省略说明")
	}
	if Excerpt([]Item{{"done", Completed}}, 1024) != "" {
		t.Error("已完成不提醒")
	}
}
