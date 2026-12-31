package learn

import (
	"testing"
)

func Test220Window(t *testing.T) {
	if LoginWindow(900, 400, 1200) != 500 {
		t.Fatal("初始化时间也要扣除")
	}
	if LoginWindow(900, 400, 50) != 50 {
		t.Fatal("平台可以缩短窗口")
	}
	if LoginWindow(900, 901, 30) != 0 || LoginWindow(900, 0, -1) != 0 {
		t.Fatal("不能重新开始计时")
	}
}
