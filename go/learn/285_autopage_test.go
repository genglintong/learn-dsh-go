package learn

import (
	"testing"
)

func Test285Policy(t *testing.T) {
	start := AutoPolicy{Auto: true}
	first := PagePolicy(start, 1, false, false)
	if first.Auto || first.Owner != 1 {
		t.Fatal("登记自定义页")
	}
	if PagePolicy(first, 2, false, true) != first {
		t.Fatal("不可重复登记")
	}
	if PagePolicy(first, 1, true, false) != start {
		t.Fatal("撤销后恢复默认策略")
	}
	second := PagePolicy(start, 2, false, false)
	if PagePolicy(second, 1, true, true) != second {
		t.Fatal("迟到的撤销不能带走新页")
	}
}
