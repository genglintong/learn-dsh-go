package learn

import (
	"testing"
)

func Test174Commit(t *testing.T) {
	saved := AcceptReport("", "7", false)
	if saved != "" {
		t.Fatal("错误的父调用")
	}
	saved = AcceptReport(saved, "9", true)
	if saved != "9" || AcceptReport(saved, "8", true) != "9" {
		t.Fatal("只提交一次")
	}
}
