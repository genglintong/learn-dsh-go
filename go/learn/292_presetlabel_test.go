package learn

import (
	"testing"
)

func Test292Display(t *testing.T) {
	labels := map[string]string{"minimal": "精简"}
	if PresetLabel("minimal", "", labels) != "精简" {
		t.Fatal("内置预设需要翻译")
	}
	if PresetLabel("minimal", "自选", labels) != "自选" {
		t.Fatal("保留作者名称")
	}
	if PresetLabel("shop", "", labels) != "shop" {
		t.Fatal("陌生编号原样显示")
	}
}
