package learn

import (
	"slices"
	"testing"
)

func Test362Walk(t *testing.T) {
	users := map[string][]string{"base": {"stock", "price", "stock"}, "price": {"cart"}, "stock": {"cart"}, "cart": {"stock"}}
	if got := ImpactedModules("base", users); !slices.Equal(got, []string{"base", "stock", "price", "cart"}) {
		t.Error(got)
	}
	if got := ImpactedModules("alone", users); !slices.Equal(got, []string{"alone"}) {
		t.Error(got)
	}
}
