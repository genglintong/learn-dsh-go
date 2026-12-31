package learn

import (
	"testing"
)

func Test324Unique(t *testing.T) {
	if PatchPermission(true, 0, false, false) != "保护" || PatchPermission(false, 1, true, true) != "允许" {
		t.Fatal("保护优先，满足所有条件才能改")
	}
	for _, s := range []string{PatchPermission(false, 0, true, true), PatchPermission(false, 2, true, true), PatchPermission(false, 1, false, true), PatchPermission(false, 1, true, false)} {
		if s != "不明确" {
			t.Fatal("有一个条件缺失就不能推定可写")
		}
	}
}
