package headless

import (
	"reflect"
	"testing"
)

func TestDeep386Tree(t *testing.T) {
	data := Fields{"货架": []any{"库存", false, 9}}
	clipped := false
	got := bounded(data, 3, 0, &clipped)
	if !clipped || !reflect.DeepEqual(got, Fields{"货": []any{"库", false, 9}}) {
		t.Fatal("键、字符串和标量")
	}
	if _, ok := data["货架"]; !ok {
		t.Fatal("不能修改原消息")
	}
	TestHeadlessStringAndDepth(t)
}
