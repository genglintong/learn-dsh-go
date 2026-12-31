package skills

import (
	"slices"
	"testing"
)

func TestDeep53TokenOrder(t *testing.T) {
	got := Gestures([]string{"open /price\n/abc-1 /price, /a--b /price", "a/b /重复 /a_b /A /abc-1\t/tax", "/", "again"})
	if !slices.Equal(got, []string{"price", "abc-1", "tax"}) {
		t.Fatalf("完整词的次序变了，得到 %q", got)
	}
	if names := Gestures([]string{"/tax"}); !slices.Equal(names, []string{"tax"}) {
		t.Fatal("上一步的名字不能留在去重表里")
	}
	t.Log(got)
}
