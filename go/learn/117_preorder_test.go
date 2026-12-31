package learn

import (
	"slices"
	"testing"
)

func Test117Walk(t *testing.T) {
	edges := map[string][]string{"R": {"P", "T"}, "P": {"M", "N"}, "M": {"P", "R"}, "T": {"M", "X"}, "O": {"Z"}}
	if got := CatalogWalk("R", edges); !slices.Equal(got, []string{"P", "M", "N", "T", "X"}) {
		t.Fatal("顺序或去重出错", got)
	}
	if len(CatalogWalk("X", edges)) != 0 {
		t.Fatal("不能把别人的孩子挂过来")
	}
}
