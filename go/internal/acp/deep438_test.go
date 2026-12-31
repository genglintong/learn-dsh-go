package acp

import (
	"dsh-lesson/internal/profile"
	"testing"
)

func TestDeep438Choice(t *testing.T) {
	current := profile.Selection{Provider: "api", Model: "flash", ReasoningEffort: "low"}
	catalog := []Fields{{"id": "pro"}}
	got, e := Select(current, catalog, false, "model", `["api","pro"]`)
	if e != nil || got.Model != "pro" || got.Provider != "api" || got.ReasoningEffort != "" {
		t.Fatalf("切换后 %v %v", got, e)
	}
	for _, tc := range []struct{ key, val string }{{"model", `["other","pro"]`}, {"reasoning_effort", "high"}, {"unknown", "off"}} {
		next, e := Select(current, catalog, true, tc.key, tc.val)
		if e == nil || next.Model != current.Model || next.ReasoningEffort != "low" {
			t.Fatal("拒绝后旧选项丢失")
		}
	}
	if off, e := Select(got, catalog, true, "reasoning_effort", "off"); e != nil || off.ReasoningEffort != "off" || off.Model != "pro" {
		t.Fatal("显式关闭应保留路由")
	}
	if again, e := Select(current, catalog, false, "model", `["api","flash"]`); e != nil || again.Model != "flash" {
		t.Fatal("目录暂时缺项时必须保留正在使用的模型")
	}
}
