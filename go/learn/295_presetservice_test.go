package learn

import (
	"testing"
)

func Test295Service(t *testing.T) {
	m := map[string]string{}
	if AddService(m, "stock", "外部", false) || len(m) != 0 {
		t.Fatal("没有隔离声明")
	}
	if !AddService(m, "stock", "", true) {
		t.Fatal("第一项应被挂入")
	}
	if AddService(m, "stock", "重复", true) || m["stock"] != "" {
		t.Fatal("空字符串也是已占用")
	}
}
