package learn

import (
	"testing"
)

func Test336Presence(t *testing.T) {
	on, off := true, false
	if AllowPluginCall(true, true, &off) != "关闭" || AllowPluginCall(true, true, &on) != "打开" {
		t.Fatal("明确选择")
	}
	if AllowPluginCall(true, true, nil) != "缺参数" {
		t.Fatal("未提供值")
	}
	if AllowPluginCall(false, true, &on) != "无入口" || AllowPluginCall(true, false, &on) != "无入口" {
		t.Fatal("宿主必须已经启用")
	}
}
