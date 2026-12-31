package learn

import (
	"testing"
)

func Test204Flush(t *testing.T) {
	if NextFlush(10, 14, 5, 2, 3, false) != 15 {
		t.Fatal("第二条不能让计时器重来")
	}
	if NextFlush(10, 12, 5, 3, 3, false) != 12 {
		t.Fatal("达到条数立即写")
	}
	if NextFlush(10, 11, 5, 2, 3, true) != 11 {
		t.Fatal("回合结束立即写")
	}
	if NextFlush(10, 18, 5, 1, 3, false) != 18 {
		t.Fatal("回调已晚就立即处理")
	}
}
