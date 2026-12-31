package learn

import (
	"slices"
	"testing"
)

func Test203Pieces(t *testing.T) {
	a, b, next := PromptPiece{"price", "7"}, PromptPiece{"tax", "1"}, PromptPiece{"price", "8"}
	before := []PromptPiece{a, b}
	if !slices.Equal(SectionUpdate(before, next, false, false), []PromptPiece{next, b}) || before[0] != a {
		t.Fatal("原位更新并保留旧快照")
	}
	if !slices.Equal(SectionUpdate(before, next, false, true), []PromptPiece{b}) {
		t.Fatal("撤下指定段")
	}
	if !slices.Equal(SectionUpdate(before, next, true, false), []PromptPiece{next}) {
		t.Fatal("重建只保留当前段")
	}
	if !slices.Equal(SectionUpdate(nil, next, false, false), []PromptPiece{next}) {
		t.Fatal("首次加入")
	}
}
