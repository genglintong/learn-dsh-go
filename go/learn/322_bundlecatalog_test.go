package learn

import (
	"slices"
	"testing"
)

func Test322Order(t *testing.T) {
	a := []string{"stock", "core"}
	if got := CatalogOrder(a, []string{"box", "stock"}, []string{"core", "demo"}); !slices.Equal(got, []string{"stock", "core", "box", "demo"}) {
		t.Fatal("按第一次出现的顺序合并", got)
	}
	if !slices.Equal(a, []string{"stock", "core"}) {
		t.Fatal("不得重排选中列表")
	}
}
