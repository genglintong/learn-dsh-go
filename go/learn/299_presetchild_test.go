package learn

import (
	"testing"
)

func Test299Inherit(t *testing.T) {
	if InheritPreset(1, 2, true) != 1 {
		t.Fatal("跟随旧父版本")
	}
	if InheritPreset(1, 2, false) != 2 {
		t.Fatal("独立会话使用新版本")
	}
	if InheritPreset(0, 2, true) != 0 {
		t.Fatal("父代理已经关闭时不能偷换")
	}
}
