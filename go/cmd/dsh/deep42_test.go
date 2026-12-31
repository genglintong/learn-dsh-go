package main

import "testing"

func TestDeep42PromptInput(t *testing.T) {
	packets := func(texts ...string) sdkUserMessage {
		value, err := sdkHookMessage(texts)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	p := sdkStepProposal{notices: []sdkUserMessage{packets("A", "B"), packets("尾")}, hint: packets("later")}
	user := packets("now", "!")
	user.Content = append(user.Content, sdkBlock{Type: "image"})
	if p.text(&user) != "AB尾now!" || p.text(nil) != "AB尾" {
		t.Fatal("先按认领次序提取正文。图片、本次检查新加的提示不进入 prompt")
	}
}
