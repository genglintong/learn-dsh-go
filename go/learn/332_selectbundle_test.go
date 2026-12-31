package learn

import (
	"slices"
	"testing"
)

func Test332Choose(t *testing.T) {
	old := []string{"core", "fruit"}
	if _, ok := ChooseBundle(old, "core", false, true, true); ok {
		t.Fatal("管理器不可下架")
	}
	if _, ok := ChooseBundle(old, "gift", true, false, false); ok {
		t.Fatal("坏包不能启用")
	}
	got, ok := ChooseBundle(old, "fruit", false, false, false)
	if !ok || !slices.Equal(got, []string{"core"}) {
		t.Fatal("坏掉的选择仍可移除")
	}
	got, ok = ChooseBundle(got, "fruit", true, true, false)
	if !ok || !slices.Equal(got, old) {
		t.Fatal("重新启用追加到末尾")
	}
}
