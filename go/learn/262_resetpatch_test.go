package learn

import (
	"slices"
	"testing"
)

func Test262Clear(t *testing.T) {
	rows := []ConfigLine{{"a", "base", false, true}, {"a", "one", false, false}, {"b", "two", false, false}, {"a", "three", true, false}}
	got := ClearOverride("a", rows)
	if !slices.Equal(got, []ConfigLine{rows[0], rows[2], {ID: "a", Disabled: true}}) {
		t.Fatal("要删掉全部旧值，留下禁用和插入")
	}
	if !slices.Equal(ClearOverride("a", got), got) || rows[3].Value != "three" {
		t.Fatal("清理应可重做且不改原稿")
	}
}
