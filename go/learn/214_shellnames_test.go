package learn

import (
	"slices"
	"testing"
)

func Test214ChildEnv(t *testing.T) {
	all := []string{"LANG", "LESSON_SLOT", "TERM", "lesson_slot"}
	if got := PublicNames(all, "LESSON_SLOT"); !slices.Equal(got, []string{"LANG", "TERM"}) {
		t.Fatal("移除大小写变体", got)
	}
	if !slices.Equal(PublicNames(all, ""), all) {
		t.Fatal("没有额外声明")
	}
}
