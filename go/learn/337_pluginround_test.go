package learn

import (
	"slices"
	"testing"
)

func Test337History(t *testing.T) {
	got := FreshReferences([]FreshMention{{false, "user", "box"}, {true, "plugin-reference", "box"}, {true, "user", "stock"}, {true, "user", "stock"}})
	if !slices.Equal(got, []string{"stock"}) {
		t.Fatal("只读取这一步的用户输入")
	}
	if len(FreshReferences([]FreshMention{{false, "user", "stock"}})) != 0 {
		t.Fatal("重放不能再次请求")
	}
}
