package agenttree

import "testing"

func TestDeep118OwnBranch(t *testing.T) {
	for _, name := range []string{"price/math", "price/math/more"} {
		if !Descendant("price", name) || !Descendant(Lead, name) {
			t.Fatal("祖先无法停止后代", name)
		}
	}
	for _, name := range []string{"price", "price2/math", "prices", "tax/price", "lead"} {
		if Descendant("price", name) {
			t.Fatal("误停了其他任务", name)
		}
	}
	if Descendant(Lead, "") || Descendant(Lead, Lead) {
		t.Fatal("根也不能停自己或空名字")
	}
}
