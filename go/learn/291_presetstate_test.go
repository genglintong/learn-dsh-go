package learn

import (
	"testing"
)

func Test291Enabled(t *testing.T) {
	if PresetEnabled("关", false, true) != "关" || PresetEnabled("待定", true, false) != "关" {
		t.Fatal("明确关闭优先")
	}
	if PresetEnabled("待定", false, false) != "待定" || PresetEnabled("开", false, true) != "待定" {
		t.Fatal("保留未知状态")
	}
	if PresetEnabled("开", false, false) != "开" {
		t.Fatal("无条件启用")
	}
}
