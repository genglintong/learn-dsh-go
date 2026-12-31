package plugin

import (
	"testing"
)

func TestDeep322Sources(t *testing.T) {
	got := CatalogNames([]string{"stock", "fruit"}, []string{"core", "stock"}, []string{"shop", "core"}, []string{"cart", "fruit"})
	same(t, got, []string{"stock", "fruit", "core", "shop", "cart"})
	q := demoManager(t)
	list, e := q.manager.ListBundles()
	must(t, e)
	same(t, len(list), 2+len(onDemandBundles))
	same(t, list[0].Name, "core")
	same(t, list[1].Name, "extra")
}
