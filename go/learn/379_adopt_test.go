package learn

import (
	"testing"
)

func Test379Resume(t *testing.T) {
	if AdoptRun("/shop", "/shop", "", false) != "接管" {
		t.Error("同目录")
	}
	if AdoptRun("/shop", "/new", "", false) != "目录不符" || AdoptRun("", "", "", false) != "目录不符" {
		t.Error("没有可核对的原目录")
	}
	if AdoptRun("/shop", "/shop", "review", false) != "缺少预设" {
		t.Error("预设")
	}
	if AdoptRun("/shop", "/shop", "", true) != "子会话" {
		t.Error("子会话")
	}
}
