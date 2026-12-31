package learn

import (
	"slices"
	"testing"
)

func Test444MenuSkills(t *testing.T) {
	for _, x := range []struct {
		cards bool
		off   string
		want  []string
	}{
		{true, "", []string{"文档", "办公", "插件", "页面"}},
		{false, "", []string{"文档", "办公"}},
		{true, "skill-office", []string{"文档", "插件", "页面"}},
		{true, "action-cards", []string{"文档", "办公"}},
		{true, "plugin-recommendations", []string{"文档", "办公", "页面"}},
	} {
		if got := MenuSkills(x.cards, map[string]bool{x.off: true}); !slices.Equal(got, x.want) {
			t.Fatalf("关闭 %q 后目录 %v", x.off, got)
		}
	}
}
