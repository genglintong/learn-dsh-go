package learn

import "testing"

func Test426PinListing(t *testing.T) {
	one := &ShopListing{[]string{"lookup", "label"}}
	source := &ListingSource{one}
	first := PinListing(source, "label")
	missing := PinListing(source, "refund")
	if first == nil || !first() || missing == nil || missing() {
		t.Fatal("先检查这一步到底声明了什么")
	}
	source.Active = &ShopListing{[]string{"lookup", "label", "refund"}}
	if first() || missing() {
		t.Fatal("新目录不应接手旧请求")
	}
	fresh := PinListing(source, "label")
	if !fresh() {
		t.Fatal("新请求应能拿到新定义")
	}
	source.Active = nil
	if fresh() || PinListing(source, "label")() || PinListing(nil, "label")() {
		t.Fatal("掉线后不能继续执行")
	}
	source.Active = one
	same := PinListing(source, "label")
	source.Active = &ShopListing{[]string{"lookup", "label"}}
	if same() {
		t.Fatal("名字和顺序完全相同，也可能是重新发布的另一份目录")
	}
}
