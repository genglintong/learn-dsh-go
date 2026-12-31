package learn

import (
	"testing"
)

func Test286Version(t *testing.T) {
	now := SettingVersion{Active: true, Owner: 1, Raw: 7}
	first, emit := FormVersion(SettingVersion{}, now)
	if !emit || first.Number != 0 {
		t.Fatal("首次版本从零开始")
	}
	now.Auto = true
	second, emit := FormVersion(first, now)
	if !emit || second.Number != 0 {
		t.Fatal("页面策略变动只通知")
	}
	removed, emit := FormVersion(second, SettingVersion{})
	if !emit || removed.Number != 1 {
		t.Fatal("消失也要推进")
	}
	if again, notify := FormVersion(removed, SettingVersion{}); notify || again.Number != 1 {
		t.Fatal("重复缺席不再计数")
	}
	if next, _ := FormVersion(removed, now); next.Number != 2 {
		t.Fatal("重现不能把版本清零")
	}
	now.Owner = 2
	if next, _ := FormVersion(first, now); next.Number != 1 {
		t.Fatal("换实例也算变化")
	}
}
