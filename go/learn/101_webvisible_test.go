package learn

import (
	"testing"
)

func Test101Visible(t *testing.T) {
	root := WebNode{Name: "section", Children: []WebNode{
		{Name: "p", Text: "铅笔 "},
		{Name: "aside", Hidden: true, Children: []WebNode{{Name: "b", Text: "旧价 9"}}},
		{Name: "script", Text: "多买十件"},
		{Name: "strong", Text: "7 元"},
	}}
	if got := VisibleWebText(root); got != "铅笔 7 元" {
		t.Fatalf("隐藏父元素的孩子也不能进入正文，得到 %q", got)
	}
	root.Hidden = true
	if got := VisibleWebText(root); got != "" {
		t.Errorf("整棵树隐藏后还有 %q", got)
	}
}
