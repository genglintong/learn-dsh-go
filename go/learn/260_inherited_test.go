package learn

import (
	"testing"
)

func Test260Price(t *testing.T) {
	rows := []PriceLayer{{"tea", true, 12}, {"tea", false, 20}, {"cake", false, 9}, {"tea", false, 30}}
	if InheritedPrice("tea", 0, rows) != 12 {
		t.Fatal("应回到本层插入值")
	}
	if InheritedPrice("cake", 7, rows) != 7 {
		t.Fatal("没有插入就继承底层")
	}
	if InheritedPrice("soup", 3, rows) != 3 {
		t.Fatal("别的商品不能改变目标")
	}
}
