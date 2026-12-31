package learn

import (
	"testing"
)

func Test256Policy(t *testing.T) {
	if n, ok := WindowAndUpdate(32768, 8192, "in-history"); n != 8192 || !ok {
		t.Fatal("模型覆盖丢失")
	}
	if n, ok := WindowAndUpdate(32768, 0, ""); n != 32768 || ok {
		t.Fatal("未知模型不继承上一条的更新方式")
	}
	if n, ok := WindowAndUpdate(32768, 8192, ""); n != 8192 || ok {
		t.Fatal("窗口与历史开关是独立字段")
	}
}
