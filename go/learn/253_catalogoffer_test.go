package learn

import (
	"slices"
	"testing"
)

func Test253Offer(t *testing.T) {
	local := []string{"flash"}
	if len(OfferIDs(false, true, local, local)) != 0 {
		t.Fatal("未授权不能展示")
	}
	if len(OfferIDs(true, true, local, []string{})) != 0 {
		t.Fatal("不能覆盖成功的空结果")
	}
	if !slices.Equal(OfferIDs(true, false, local, nil), local) {
		t.Fatal("暂时离线仍有本地表")
	}
	if !slices.Equal(OfferIDs(true, true, local, []string{"new"}), []string{"new"}) {
		t.Fatal("只显示服务列出的模型")
	}
}
