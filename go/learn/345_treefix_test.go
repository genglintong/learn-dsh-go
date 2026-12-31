package learn

import (
	"testing"
)

func Test345Repair(t *testing.T) {
	if RepairOption(true) != "--frozen-lockfile" || RepairOption(false) != "--config.lockfile=false" {
		t.Fatal("按修复前文件状态选择")
	}
}
