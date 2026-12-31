package agenttree

import (
	"slices"
	"testing"
)

func TestDeep117StableOrder(t *testing.T) {
	edges := []Link{{"P", "R"}, {"T", "R"}, {"M", "P"}, {"Q", "M"}, {"M", "T"}, {"R", "T"}, {"Y", "T"}, {"Z", "ghost"}, {"", "M"}}
	got := Order("R", edges)
	if !slices.Equal(got, []int{0, 2, 3, 1, 6}) {
		t.Fatal("登记位置应按先序返回", got)
	}
	if len(Order("absent", edges)) != 0 {
		t.Fatal("不能从另一个根取成员")
	}
}
