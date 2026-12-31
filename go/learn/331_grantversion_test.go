package learn

import (
	"slices"
	"testing"
)

func Test331Risk(t *testing.T) {
	old := []string{"1.0.0"}
	if _, ok := AdjustGrant(old, "2.0.0", "2.0.0", true, false); ok {
		t.Fatal("显式接受风险")
	}
	if _, ok := AdjustGrant(old, "2.0.0", "1.0.0", true, true); ok {
		t.Fatal("不能为另一个运行时授权")
	}
	add, ok := AdjustGrant(old, "2.0.0", "2.0.0", true, true)
	if !ok || !slices.Equal(add, []string{"1.0.0", "2.0.0"}) {
		t.Fatal("添加当前版本")
	}
	drop, ok := AdjustGrant(add, "2.0.0", "1.0.0", false, false)
	if !ok || !slices.Equal(drop, []string{"2.0.0"}) || add[0] != "1.0.0" {
		t.Fatal("旧版可以撤销")
	}
}
