package plugin

import (
	"errors"
	"slices"
	"testing"
)

func TestDeep415LayerSelect(t *testing.T) {
	before := manifestView{dependencies: []string{"disabled", "gone", "tax", "changed"}}
	after := manifestView{dependencies: []string{"disabled", "tax", "changed", "stock", "paper", "alarm"}, selected: []string{"base", "gone", "changed", "tax"}}
	orig := slices.Clone(after.selected)
	inspect := func(name string, added bool) (bool, error) {
		if slices.Contains([]string{"base", "gone", "disabled"}, name) {
			t.Errorf("多读了 %s 的包清单", name)
		}
		if added == slices.Contains(before.dependencies, name) {
			t.Errorf("把 %s 的新旧状态弄反了", name)
		}
		return name != "paper" && name != "changed", nil
	}
	next, plain, e := reconcileSelection(before, after, inspect)
	if e != nil || !slices.Equal(next, []string{"base", "tax", "stock", "alarm"}) || !slices.Equal(plain, []string{"paper"}) {
		t.Errorf("选中顺序 %v，普通依赖 %v", next, plain)
	}
	next, _, e = reconcileSelection(before, after, func(name string, added bool) (bool, error) {
		if name == "alarm" {
			return false, ErrPlatform
		}
		return inspect(name, added)
	})
	if !errors.Is(e, ErrPlatform) || next != nil || !slices.Equal(orig, after.selected) {
		t.Error("批量检查失败时不许交付半份列表或修改原列表")
	}
}
