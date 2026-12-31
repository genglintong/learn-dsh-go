package learn

import (
	"slices"
	"testing"
)

func Test250CatalogChoice(t *testing.T) {
	base := []string{"flash", "pro"}
	if !slices.Equal(CatalogChoice(base, nil, false), base) {
		t.Fatal("省略时丢失内建表")
	}
	if len(CatalogChoice(base, []string{}, true)) != 0 {
		t.Fatal("又填回了默认模型")
	}
	chosen := []string{"store"}
	out := CatalogChoice(base, chosen, true)
	chosen[0] = "legacy"
	if !slices.Equal(out, []string{"store"}) {
		t.Fatal("不能合并或共享底层数组")
	}
}
