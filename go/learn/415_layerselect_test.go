package learn

import (
	"slices"
	"testing"
)

func Test415PlanBundles(t *testing.T) {
	before := []string{"disabled", "gone", "tax", "changed"}
	selected := []string{"base", "gone", "tax", "changed"}
	after := []string{"disabled", "tax", "changed", "stock", "paper", "alarm"}
	next := PlanBundles(before, after, selected, func(s string) bool {
		if s == "base" || s == "gone" || s == "disabled" {
			t.Errorf("不必查 %s 的包清单", s)
		}
		return s != "paper" && s != "changed"
	})
	if !slices.Equal(next, []string{"base", "tax", "stock", "alarm"}) {
		t.Errorf("保留旧顺序，按依赖顺序补入本次新增项，得到 %v", next)
	}
	if !slices.Equal(selected, []string{"base", "gone", "tax", "changed"}) {
		t.Error("旧列表不能被原地修改")
	}
	repeated := PlanBundles(nil, []string{"stock"}, []string{"stock"}, func(string) bool { return true })
	if !slices.Equal(repeated, []string{"stock"}) {
		t.Error("已选中的新依赖不得重复追加")
	}
}
