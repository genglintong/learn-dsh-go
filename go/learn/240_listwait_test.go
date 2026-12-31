package learn

import (
	"testing"
)

func Test240Fresh(t *testing.T) {
	if ListingAction(false, true, 10, 10) != "空目录" || ListingAction(true, false, 0, 10) != "等待首轮" {
		t.Fatal("先判断登录，再判断加载状态")
	}
	if ListingAction(true, true, 9, 10) != "立即返回" || ListingAction(true, true, 10, 10) != "先返回再刷新" || ListingAction(true, true, 0, 0) != "先返回再刷新" {
		t.Fatal("到期边界")
	}
}
