package learn

import (
	"testing"
)

func Test201Created(t *testing.T) {
	if CreatedThrough(12, 0, false) != 13 {
		t.Fatal("创建可见时须包括恢复标记")
	}
	if CreatedThrough(13, 0, true) != 13 {
		t.Fatal("相邻两次重开不叠加标记")
	}
	if CreatedThrough(12, 2, true) != 15 {
		t.Fatal("先修复再结束恢复")
	}
}
