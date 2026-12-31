package learn

import (
	"testing"
)

func Test197Anchor(t *testing.T) {
	rows := []RestartCell{{5, true}, {2, true}, {4, true}, {9, false}}
	if n, ok := FirstLogRead(rows[:3]); !ok || n != 2 {
		t.Fatal("读回一个已见位置")
	}
	if n, ok := FirstLogRead(rows); !ok || n != 0 {
		t.Fatal("有单元无法恢复")
	}
	if n, ok := FirstLogRead([]RestartCell{{-1, true}}); !ok || n != 0 {
		t.Fatal("空进度从零开始")
	}
	if _, ok := FirstLogRead(nil); ok {
		t.Fatal("没有注册单元")
	}
}
