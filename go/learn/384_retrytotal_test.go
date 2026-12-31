package learn

import (
	"testing"
)

func Test384Sum(t *testing.T) {
	if n, ok := AttemptTotal([][]int{{1, 3}, {9}}); n != 12 || !ok {
		t.Error(n, ok)
	}
	if _, ok := AttemptTotal([][]int{nil, {9}}); ok {
		t.Error("漏了一次")
	}
	if n, ok := AttemptTotal([][]int{{0}}); n != 0 || !ok {
		t.Error("零值也算样本")
	}
	if _, ok := AttemptTotal(nil); ok {
		t.Error("没尝试")
	}
}
