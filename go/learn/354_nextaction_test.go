package learn

import (
	"testing"
)

func Test354FollowUp(t *testing.T) {
	for _, v := range [][4]string{{"applied", "", "", ""}, {"restart-required", "", "", "重启"}, {"overridden", "", "", "检查更高优先级"}, {"cancelled", "", "", "确认已还原"}, {"failed", "unknown-plugin", "disk-full", "重新列出条目"}, {"failed", "operation-error", "disk-full", "释放磁盘空间"}, {"failed", "other", "", "检查诊断"}} {
		if ManagerAdvice(v[0], v[1], v[2]) != v[3] {
			t.Fatal("下一步应为", v[3])
		}
	}
}
