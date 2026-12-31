package web

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDeep104Summary(t *testing.T) {
	src := Source{URL: "https://shop.example/list", Snippet: "原始摘录", Summary: "  单价 \n🌕  七元 "}
	for budget, want := range map[int]string{1: "…", 5: "单价 …", 6: "单价 🌕…", 8: "单价 🌕 七元"} {
		if got := excerpt(src, budget); got != want {
			t.Errorf("预算 %d，摘要 %q，希望 %q", budget, got, want)
		}
	}
	out := renderSearch(Result{Sources: []Source{src}}, 6)
	encoded, err := json.Marshal(out.Meta)
	if err != nil || strings.Contains(string(encoded), "单价") || !strings.Contains(string(encoded), "原始摘录") {
		t.Fatal("元数据应保留原摘录并去掉摘要")
	}
	src.Summary = "  "
	if got := excerpt(src, 1); got != src.Snippet {
		t.Fatalf("没有摘要时应使用原摘录，得到 %q", got)
	}
}
