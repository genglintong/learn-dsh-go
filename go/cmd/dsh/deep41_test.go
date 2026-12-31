package main

import (
	"slices"
	"testing"
)

func TestDeep41HookMessage(t *testing.T) {
	texts := []string{"one", "two"}
	first, err := sdkHookMessage(texts)
	if err != nil {
		t.Fatal(err)
	}
	again, err := sdkHookMessage(texts)
	if err != nil || first.ID == again.ID || first.Role != "user" || first.Source["kind"] != "hooks-claude-code" {
		t.Fatal("每次贡献一个独立的有来源的消息")
	}
	got := first.contextMessage()
	if !got.SDKContext || !slices.Equal(got.UserBlocks, texts) {
		t.Fatal("两条提示需要两个文本块")
	}
	if _, ok := first.prompt(); ok {
		t.Fatal("不能冒充用户主动提交的新回合")
	}
}
