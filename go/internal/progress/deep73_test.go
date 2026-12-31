package progress

import (
	"strings"
	"testing"
)

func TestDeep73Observe(t *testing.T) {
	c := RepeatConfig{Thresholds: []int{2, 4}, Include: Patterns([]string{"r*", "tool.x"}), Exclude: Patterns([]string{"read_*", "wait"}), Restart: Patterns([]string{"wait"}), Preview: 6}
	var chain Chain
	for _, step := range []struct {
		name, raw string
		failed    bool
		count     int
		note      string
	}{
		{"read", `{"x":"file-1"}`, false, 1, ""}, {"read", `{"x":"file-2"}`, false, 1, ""},
		{"toolax", `{}`, false, 1, ""}, {"read_image", `{}`, false, 1, ""},
		{"read", `{"x":"file-2"}`, true, 2, "read × 2"}, {"read", `{"x":"file-2"}`, true, 3, ""},
		{"wait", `{}`, true, 3, ""}, {"read", `{"x":"file-2"}`, false, 4, "read × 4"},
		{"read", `{"x":"file-2"}`, true, 5, ""}, {"wait", `{}`, false, 0, ""},
		{"read", `{"x":"file-2"}`, false, 1, ""}, {"read", `{"x":"file-2"}`, false, 2, "read × 2"},
	} {
		n := chain.Observe(&c, step.name, step.raw, step.failed)
		var got string
		if n != nil {
			got = n.Summary
			if chain.Count == 2 && n.Text != gentle {
				t.Error("第一次阈值应给短提醒")
			}
			if chain.Count == 4 && !strings.Contains(n.Text, `{"x":"… (+8 more chars)`) {
				t.Errorf("参数预览不对 %q", n.Text)
			}
		}
		t.Logf("%s 失败=%t → 计数 %d 通知 %q", step.name, step.failed, chain.Count, got)
		if chain.Count != step.count || got != step.note {
			t.Errorf("want %d %q", step.count, step.note)
		}
	}
}
