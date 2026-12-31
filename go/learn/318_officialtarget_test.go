package learn

import (
	"testing"
)

func Test318Target(t *testing.T) {
	if BundleLocation(false, 0, false, false) != "发行包" {
		t.Fatal("发行版使用固定版本")
	}
	if BundleLocation(true, 1, true, true) != "工作区链接" {
		t.Fatal("完整源码树")
	}
	for _, v := range []string{BundleLocation(true, 2, true, true), BundleLocation(true, 1, false, true), BundleLocation(true, 1, true, false)} {
		if v != "停止" {
			t.Fatal("不可猜测来源")
		}
	}
}
