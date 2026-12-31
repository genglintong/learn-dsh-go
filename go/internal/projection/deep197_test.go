package projection

import (
	"testing"
)

func TestDeep197Overlap(t *testing.T) {
	rows := Rows{"title": {1, 4, "basket"}, "price": {2, 7, 8.0}, "hidden": {1, 3, 4.0}}
	if n, ok := units().Floor(rows); !ok || n != 3 {
		t.Fatal("私有单元也要恢复且保留重叠")
	}
	rows["price"] = Row{1, 7, 8.0}
	if n, ok := units().Floor(rows); !ok || n != 0 {
		t.Fatal("价格版本已变")
	}
	delete(rows, "price")
	if n, ok := units().Floor(rows); !ok || n != 0 {
		t.Fatal("缺价格")
	}
	if _, ok := (Registry{}).Floor(rows); ok {
		t.Fatal("空注册表无须读日志")
	}
}
