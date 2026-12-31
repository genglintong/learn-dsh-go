package learn

import (
	"testing"
)

func Test115Names(t *testing.T) {
	if NameBranch("lead", "price") != "price" || NameBranch("", "tax") != "tax" {
		t.Fatal("根孩子不带根前缀")
	}
	left, right := NameBranch("price", "math"), NameBranch("tax", "math")
	if left != "price/math" || right != "tax/math" || left == right {
		t.Fatal("两个 math 不应冲突")
	}
	if NameBranch(left, "more") != "price/math/more" {
		t.Fatal("不得丢掉祖先名")
	}
}
