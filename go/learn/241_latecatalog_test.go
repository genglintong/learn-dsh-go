package learn

import (
	"testing"
)

func Test241Late(t *testing.T) {
	if CommitListing(1, 2, "A", "B", true) != "B" {
		t.Fatal("旧结果覆盖了新目录")
	}
	if CommitListing(2, 2, "", "B", false) != "B" {
		t.Fatal("断网丢掉了最后一次成功结果")
	}
	if CommitListing(2, 2, "C", "B", true) != "C" {
		t.Fatal("拒绝了新结果")
	}
}
