package learn

import (
	"slices"
	"testing"
)

func Test42ClaimBeforeCheck(t *testing.T) {
	q := []string{"init"}
	cwd := "root"
	got := ProposeInput(&q, "ready", func(text string) (bool, string) {
		if text != "initready" {
			t.Errorf("检查者收到 %q", text)
		}
		q = append(q, "moved")
		cwd = "pkg"
		return true, "test"
	}, func() string { return cwd })
	if !got.Enter || !slices.Equal(got.Messages, []string{"init", "ready", "pkg", "test"}) || !slices.Equal(q, []string{"moved"}) {
		t.Fatalf("本步 %+v，队列 %v", got, q)
	}
	denied := ProposeInput(&q, "", func(s string) (bool, string) { return false, "secret" }, func() string { t.Fatal("拒绝后不进模型"); return "" })
	if denied.Enter || denied.Checked != "moved" || len(denied.Messages) != 0 || len(q) != 0 {
		t.Fatal("拒绝必须消费这一批，不能泄漏内容")
	}
	empty := ProposeInput(&q, "", func(s string) (bool, string) { t.Fatal("工具后没有新输入"); return true, "" }, func() string { return "" })
	if !empty.Enter {
		t.Fatal("结果仍须交给模型")
	}
}
