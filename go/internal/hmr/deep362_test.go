package hmr

import (
	"testing"
)

func TestDeep362MultipleRoots(t *testing.T) {
	users := Graph{"price": {"stock", "cart"}, "stock": {"bill"}, "cart": {"bill", "cart"}, "bill": {"price"}}
	got := users.Reach([]string{"price", "stock", "price", "other"})
	same(t, got, []string{"price", "stock", "other", "cart", "bill"})
	same(t, len(users.Reach(nil)), 0)
}
