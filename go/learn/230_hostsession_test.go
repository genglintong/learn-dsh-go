package learn

import (
	"testing"
)

func Test230Delivery(t *testing.T) {
	if !HostDelivery(true, "shop", "shop", "shop") || !HostDelivery(true, "shop", "shop", "") {
		t.Fatal("相同目标可以交付")
	}
	if HostDelivery(false, "shop", "shop", "") || HostDelivery(true, "shop", "other", "") || HostDelivery(true, "shop", "shop", "other") {
		t.Fatal("关闭或改写目标后不能交付")
	}
}
