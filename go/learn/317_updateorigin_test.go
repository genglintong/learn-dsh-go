package learn

import (
	"testing"
)

func Test317Restore(t *testing.T) {
	if !Replaceable(true, false, "stock", "stock@1.0.0") {
		t.Fatal("同名软件源可恢复")
	}
	if Replaceable(false, false, "stock", "stock@1") || Replaceable(true, true, "stock", "stock@1") {
		t.Fatal("拒绝未安装或受保护的包")
	}
	if Replaceable(true, false, "stock", "stock@npm:alias") || Replaceable(true, false, "stock", "another@1") {
		t.Fatal("别名不是同一软件包")
	}
}
