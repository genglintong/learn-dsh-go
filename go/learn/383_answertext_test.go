package learn

import (
	"testing"
)

func Test383Blocks(t *testing.T) {
	rows := [][]VisibleBlock{{{"text", "查库存"}}, {{"text", "余"}, {"tool", "查"}, {"text", "七件"}}, {{"thinking", "草稿"}}}
	if got := VisibleAnswer(rows); got != "余七件" {
		t.Error(got)
	}
	if VisibleAnswer(rows[2:]) != "" {
		t.Error("非正文")
	}
}
