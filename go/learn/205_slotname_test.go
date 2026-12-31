package learn

import (
	"testing"
)

func Test205Names(t *testing.T) {
	if !PairName("shop/price") || !PairName("a1/shop-2") {
		t.Fatal("两段有效的名称")
	}
	for _, s := range []string{"shop", "/price", "shop/", "shop/A", "shop/2nd", "shop/a_b", "a/b/c", "a/键"} {
		if PairName(s) {
			t.Fatal("无效键", s)
		}
	}
}
