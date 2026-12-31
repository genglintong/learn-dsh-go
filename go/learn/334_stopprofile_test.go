package learn

import (
	"testing"
)

func Test334Usage(t *testing.T) {
	if CanUninstall(false, true, false, false) || CanUninstall(true, false, true, false) || CanUninstall(true, true, true, true) {
		t.Fatal("管理保护、曾经启动或实例尚未退出")
	}
	if !CanUninstall(true, true, true, false) || !CanUninstall(true, false, false, false) {
		t.Fatal("可移除并且不再使用")
	}
}
