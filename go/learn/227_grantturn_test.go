package learn

import (
	"testing"
)

func Test227Late(t *testing.T) {
	if RejectGeneration(1, 2, true) {
		t.Fatal("登录已换代")
	}
	if RejectGeneration(2, 2, false) {
		t.Fatal("记录已经变化")
	}
	if !RejectGeneration(2, 2, true) {
		t.Fatal("当前请求可以失效当前记录")
	}
}
