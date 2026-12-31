package learn

import (
	"testing"
)

func Test346Commit(t *testing.T) {
	if !StartApplying(false, true) {
		t.Fatal("验证通过可以提交")
	}
	if StartApplying(true, true) || StartApplying(false, false) || StartApplying(true, false) {
		t.Fatal("尚未满足提交条件")
	}
}
