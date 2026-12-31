package learn

import (
	"testing"
)

func Test213Proof(t *testing.T) {
	if ProveGrant(false, false, true, true) != "授权成功" {
		t.Fatal("已写入")
	}
	if ProveGrant(false, false, false, true) != "缺少提交证据" || ProveGrant(false, false, true, false) != "缺少提交证据" {
		t.Fatal("旧值或删除不能证明成功")
	}
	if ProveGrant(true, true, false, false) != "已取消" || ProveGrant(false, true, true, true) != "失败" {
		t.Fatal("结算优先级")
	}
}
