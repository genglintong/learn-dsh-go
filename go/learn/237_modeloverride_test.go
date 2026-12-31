package learn

import (
	"testing"
)

func Test237Atomic(t *testing.T) {
	if v, ok := TryWindow(8700, 12000, 0, false); !ok || v != 12000 {
		t.Fatal("有效覆盖没有应用")
	}
	if v, ok := TryWindow(8700, 12000, 64, false); ok || v != 8700 {
		t.Fatal("出错时不应部分应用")
	}
	if v, ok := TryWindow(8700, 0, 64, true); ok || v != 8700 {
		t.Fatal("窗口必须为正数")
	}
}
