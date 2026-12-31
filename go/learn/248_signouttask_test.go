package learn

import (
	"testing"
)

func Test248Keep(t *testing.T) {
	if stop, n := CancelMember(true, "deepseek-account", 2); !stop || n != 2 {
		t.Fatal("正在等待的工具应取消，未处理的信件不能一起丢掉")
	}
	if stop, n := CancelMember(false, "deepseek-account", 1); stop || n != 1 {
		t.Fatal("空闲会话不处理")
	}
	if stop, _ := CancelMember(true, "deepseek-official", 2); stop {
		t.Fatal("不能跨路线取消")
	}
}
