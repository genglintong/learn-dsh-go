package learn

import (
	"slices"
	"testing"
)

func Test276Editable(t *testing.T) {
	page := FormField{Name: "page", Children: []FormField{{Name: "accent", Live: true}, {Name: "host"}}}
	if got := EditableFields([]FormField{page}); !slices.Equal(got, []string{"page.accent"}) {
		t.Fatal("不能把同层的普通字段也带出来")
	}
	page.Live = true
	if got := EditableFields([]FormField{page}); !slices.Equal(got, []string{"page"}) {
		t.Fatal("可在线编辑的父节点覆盖整个子树")
	}
	page.Live = false
	page.Children[0].Live = false
	if len(EditableFields([]FormField{page})) != 0 {
		t.Fatal("没有可编辑后代就不应生成页面")
	}
}
