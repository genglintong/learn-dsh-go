package learn

import (
	"slices"
	"testing"
)

func Test441DeskUpdates(t *testing.T) {
	rows := []DeskEvent{{Shop: "b", Kind: "tool/call"}, {Shop: "a", Kind: "assistant/message", Usage: true, Blocks: []string{"tool-call"}},
		{Shop: "a", Kind: "tool/call"}, {Shop: "a", Kind: "tool/result", Failed: true},
		{Shop: "a", Kind: "assistant/message", Blocks: []string{"reasoning", "text"}, Usage: true}, {Shop: "a", Kind: "turn/end"}}
	if got := DeskUpdates("a", rows); !slices.Equal(got, []string{"用量", "开始", "失败", "思考", "答复", "用量"}) {
		t.Fatalf("通知序列 %v", got)
	}
	if got := DeskUpdates("b", rows); !slices.Equal(got, []string{"开始"}) {
		t.Fatalf("归属错误 %v", got)
	}
}
