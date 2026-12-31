package learn

import (
	"testing"
)

func Test212Gate(t *testing.T) {
	if CommitGate(2, 1, false, false) != "过期" || CommitGate(2, 2, true, false) != "已取消" {
		t.Fatal("拒绝过期和已取消的申请")
	}
	if CommitGate(2, 2, true, true) != "等提交" || CommitGate(2, 2, false, false) != "提交" {
		t.Fatal("区分能否开始写入")
	}
}
