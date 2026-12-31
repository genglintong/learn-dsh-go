package learn

import (
	"testing"
)

func Test106PickPrompt(t *testing.T) {
	events := []PromptEvent{{0, "working-directory", "cwd"}, {2, "user", " \n"}, {5, "user", "铅笔"}, {9, "user", "尺子"}}
	if got := PickPrompt(events, false); got != 5 {
		t.Fatalf("选中的序号 %d，应该是 5", got)
	}
	if PickPrompt(events, true) != -1 || PickPrompt(events[:2], false) != -1 || PickPrompt(nil, false) != -1 {
		t.Fatal("这次不应重命名")
	}
	if PickPrompt([]PromptEvent{{0, "user", "hi"}}, false) != 0 {
		t.Fatal("序号 0 合法")
	}
}
