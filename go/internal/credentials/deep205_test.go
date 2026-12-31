package credentials

import (
	"testing"
)

func TestDeep205Pair(t *testing.T) {
	k, e := ParseKey("shop/order-2")
	if e != nil || k.Scope() != "shop" || k.ID() != "order-2" {
		t.Fatal("作用域与编号")
	}
	for _, s := range []string{"shop/cart/a", "shop", "/cart", "2shop/cart", "shop/cart_2", "Shop/cart", "shop/-cart"} {
		if _, e := ParseKey(s); e == nil {
			t.Fatal("不能构造记录键", s)
		}
	}
}
