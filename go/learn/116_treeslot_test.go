package learn

import (
	"testing"
)

func Test116Pool(t *testing.T) {
	live := map[string]bool{"price": true, "tax": false}
	if CanActivate(live, "price/math", 1) || !CanActivate(live, "price", 1) {
		t.Fatal("不能用满额阻塞已有成员的收信")
	}
	if !CanActivate(live, "price/math", 2) {
		t.Fatal("已退出成员不占名额")
	}
	live["price/math"] = true
	if CanActivate(live, "tax", 2) {
		t.Fatal("跨层也要计数")
	}
	live["price"] = false
	if !CanActivate(live, "tax", 2) {
		t.Fatal("结束后未归还")
	}
}
