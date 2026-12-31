package learn

import (
	"testing"
)

func Test274Choice(t *testing.T) {
	if ReopenChoice(true, "b", "a", "c") != "b" {
		t.Fatal("先恢复尚未使用的选择")
	}
	if ReopenChoice(true, "", "a", "c") != "a" {
		t.Fatal("已请求的模型有自己的历史")
	}
	if ReopenChoice(true, "", "", "c") != "c" || ReopenChoice(false, "b", "a", "c") != "c" {
		t.Fatal("空会话才回退到默认值")
	}
}
