package learn

import (
	"slices"
	"testing"
)

func Test296Ready(t *testing.T) {
	order, ok := MountPasses([]PresetPlugin{{"bill", "price"}, {"price", "stock"}, {"stock", ""}})
	if !ok || !slices.Equal(order, []string{"stock", "price", "bill"}) {
		t.Fatal("先挂依赖", order)
	}
	if _, ok = MountPasses([]PresetPlugin{{"bill", "price"}, {"price", "bill"}}); ok {
		t.Fatal("闭环没有进展")
	}
	if order, ok = MountPasses([]PresetPlugin{{"stock", ""}, {"price", "missing"}}); ok || !slices.Equal(order, []string{"stock"}) {
		t.Fatal("失败时知道哪些条目要清理")
	}
}
