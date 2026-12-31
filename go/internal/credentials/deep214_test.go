package credentials

import (
	"testing"
)

func TestDeep214Private(t *testing.T) {
	aliases := "SHOP_SLOT, BASKET_ALIAS"
	for _, name := range []string{DefaultRef, "DSH_MODEL_SHOP_API_KEY", "shop_slot", "BASKET_ALIAS"} {
		if !PrivateName(name, aliases) {
			t.Fatal("应当从继承环境移除", name)
		}
	}
	for _, name := range []string{"LANG", "TERM", "SHOP"} {
		if PrivateName(name, aliases) {
			t.Fatal("不能误伤普通变量", name)
		}
	}
	if ModelRefAllowed("SHOP_SLOT", "") || !ModelRefAllowed("SHOP_SLOT", aliases) {
		t.Fatal("别名由宿主明确指定")
	}
}
