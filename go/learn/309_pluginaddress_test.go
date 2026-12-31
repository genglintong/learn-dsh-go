package learn

import (
	"testing"
)

func Test309Split(t *testing.T) {
	if n, r, ok := PackageRequest(" @shop/stock@2 "); !ok || n != "@shop/stock" || r != "2" {
		t.Fatal("第二个符号才分隔版本")
	}
	if n, r, ok := PackageRequest("@shop/stock"); !ok || n != "@shop/stock" || r != "" {
		t.Fatal("全名不带版本")
	}
	for _, v := range []string{"", "box@"} {
		if _, _, ok := PackageRequest(v); ok {
			t.Fatal("缺少名称或版本")
		}
	}
}
