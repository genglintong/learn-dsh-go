package learn

import (
	"slices"
	"testing"
)

func Test393MigrateBundles(t *testing.T) {
	previous := []string{"base", "web-app", "headless"}
	got := MigrateBundles("headless", previous)
	if !slices.Equal(got, []string{"base", "headless"}) {
		t.Error("旧版 headless 精确命中")
	}
	custom := MigrateBundles("shop", previous)
	if !slices.Equal(custom, previous) {
		t.Error("用户的同序选择属于另一个配置")
	}
	if len(custom) > 0 {
		custom[0] = "edit"
	}
	if previous[0] != "base" {
		t.Error("修改结果不应污染源清单")
	}
	explicit := []string{"web-app", "base", "headless", "retired", "tax"}
	kept := MigrateBundles("headless", explicit)
	if !slices.Equal(kept, []string{"web-app", "base", "headless", "tax"}) || !slices.Equal(MigrateBundles("headless", kept), kept) {
		t.Error("用户顺序不变，移除退役项，第二次执行不再改变结果")
	}
}
