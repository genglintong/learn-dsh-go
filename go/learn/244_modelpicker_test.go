package learn

import (
	"testing"
)

func Test244Rows(t *testing.T) {
	offered := []PickerModel{{ID: "shop"}, {ID: "small", Name: "Small", Limit: 10}}
	if len(PickerRows(false, offered, 1234)) != 0 {
		t.Fatal("退出后仍可见")
	}
	rows := PickerRows(true, offered, 1234)
	if len(rows) != 2 || rows[0].Name != "shop" || rows[0].Limit != 1234 || rows[1] != offered[1] {
		t.Fatal("补默认值时覆盖了显式值")
	}
	if offered[0].Name != "" {
		t.Fatal("改到了原始目录")
	}
}
