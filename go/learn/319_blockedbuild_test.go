package learn

import (
	"slices"
	"testing"
)

func Test319Names(t *testing.T) {
	got := BuildNames("Ignored build scripts: stock, *, fruit?, @shop/box,  ")
	if !slices.Equal(got, []string{"stock", "@shop/box"}) {
		t.Fatal("审批需要具体名称", got)
	}
	if len(BuildNames("installing stock")) != 0 {
		t.Fatal("普通输出不能创建审批项")
	}
}
