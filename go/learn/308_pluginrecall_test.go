package learn

import (
	"testing"
)

func Test308Limits(t *testing.T) {
	if p, r, n := RecallBudget(11, 15); p != 8 || r != 12 || n != 3 {
		t.Fatal("分别计算整条消息和单个包的上限")
	}
	if p, r, n := RecallBudget(3, 5); p != 3 || r != 5 || n != 0 {
		t.Fatal("不补齐不存在的记录")
	}
}
