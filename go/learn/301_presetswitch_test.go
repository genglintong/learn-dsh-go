package learn

import (
	"testing"
)

func Test301Gate(t *testing.T) {
	if CanSwitchPreset(true, true, true) != "锁定" {
		t.Fatal("先守回合边界")
	}
	if CanSwitchPreset(false, true, true) != "跳过" {
		t.Fatal("重复请求应跳过")
	}
	if CanSwitchPreset(false, false, true) != "写入" || CanSwitchPreset(false, true, false) != "写入" {
		t.Fatal("换代或缺记录仍要写")
	}
}
