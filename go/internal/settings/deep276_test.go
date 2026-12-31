package settings

import (
	"testing"
)

func TestDeep276Live(t *testing.T) {
	f := load(t)
	tree := Form(f.Schema)
	if tree == nil || tree.Dict["page"] == nil || tree.Dict["page"].Dict["accent"] == nil || tree.Dict["page"].Dict["host"] != nil {
		t.Fatal("保留页面的可编辑子树")
	}
	if Form(f.Schema.Dict["page"].Dict["host"]) != nil {
		t.Fatal("普通字段不能生成页面")
	}
	eq(t, expand(tree.wire(), tree.wire().UID), f.Clean)
}
