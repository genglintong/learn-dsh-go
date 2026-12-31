package agenttree

import "testing"

func TestDeep115LocalNames(t *testing.T) {
	parent := ChildPath(Lead, "price")
	nested := ChildPath(parent, "math")
	if parent != "price" || nested != "price/math" || nested == ChildPath("tax", "math") {
		t.Fatal("局部名字被当成了全局名字")
	}
	if ChildPath("", "tax") != "tax" || ParentPath(nested) != parent || ParentPath(parent) != Lead || ChildPath(nested, "more") != "price/math/more" {
		t.Fatal("反向查找的父级不对")
	}
}
