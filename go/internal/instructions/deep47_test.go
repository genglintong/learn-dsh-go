package instructions

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDeep47EveryBoundary(t *testing.T) {
	for _, s := range []string{"", "甲a😀乙", "e\u0301", "</system-reminder>"} {
		for n := -1; n <= len(s)+1; n++ {
			got := Prefix(s, n)
			if !utf8.ValidString(got) || !strings.HasPrefix(s, got) || len(got) > max(0, n) {
				t.Fatalf("第 %d 字节得到无效前缀 %q", n, got)
			}
			_, size := utf8.DecodeRuneInString(s[len(got):])
			if size > 0 && len(got)+size <= n {
				t.Fatalf("前缀过短，还放得下一个码点，限制 %d，已经取 %d", n, len(got))
			}
		}
	}
}

func TestDeep47TwoBudgets(t *testing.T) {
	cfg := Defaults()
	home := Homes{DSH: "/tmp/home"}.globals()[0]
	files := []file{{home, strings.Repeat("g", 180), "set"}, {cfg.project("/tmp", ".")[0], "base", "set"}, {cfg.project("/tmp", ".")[1], strings.Repeat("甲", 151), "set"}}
	out := render(files, 425, false, false)
	if len(out.text) != 526 || len(out.included()) != 2 || !strings.Contains(out.text, "453 to 18 bytes") || strings.Count(out.text, "甲") != 6 {
		t.Fatal("两条预算独立计算再合并")
	}
	if out.included()[1].change().Digest != digest(files[2].text) {
		t.Fatal("版本必须描述完整正文")
	}
	t.Log("全局保留 19 字节，项目保留 18 字节，合并后共", len(out.text), "字节")
}
