package harness

import (
	"strings"
	"testing"
)

func TestDeep14AtomicEdit(t *testing.T) {
	const path = "sample.go"
	for _, tc := range []struct {
		name, src, old, next string
		all                  bool
		want                 string
		code                 Code
	}{
		{"不匹配", "one", "two", "x", false, "one", "no_match"},
		{"有歧义", "one one", "one", "x", false, "one one", "ambiguous_match"},
		{"无变化", "one", "one", "one", false, "one", "invalid_arguments"},
		{"空匹配", "one", "", "x", true, "one", "invalid_arguments"},
		{"指定全部", "aa+aa", "aa", "x", true, "x+x", ""},
		{"只替换原文一次", "a", "a", "aa", false, "aa", ""},
		{"换行归一", "a\nb", "a\r\n", "x\r\n", false, "x\nb", ""},
		{"保留空文本", "a", "a", "", false, "", ""},
		{"正好上限", strings.Repeat("a", maxFileBytes/2), "a", "xy", true, strings.Repeat("xy", maxFileBytes/2), ""},
		{"按字节计费", strings.Repeat("a", maxFileBytes/2), "a", "价", true, strings.Repeat("a", maxFileBytes/2), "file_too_large"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := NewWorkbench()
			w.files[path] = tc.src
			out := w.edit(path, map[string]any{"old_string": tc.old, "new_string": tc.next, "replace_all": tc.all})
			got, _ := w.Source(path)
			if out.Code != tc.code || got != tc.want {
				t.Fatalf("错误码 %q，长度 %d，期望 %q 和 %d。失败时要保留原文", out.Code, len(got), tc.code, len(tc.want))
			}
		})
	}
}
