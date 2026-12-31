package learn

import (
	"testing"
)

func Test293Order(t *testing.T) {
	zero, one := 0, 1
	a, b := PresetOption{"store", &zero}, PresetOption{"gift", &one}
	if !PresetBefore(a, b) || PresetBefore(b, a) || PresetBefore(a, a) {
		t.Fatal("数值次序")
	}
	b.Order = &zero
	if PresetBefore(a, b) || !PresetBefore(b, a) {
		t.Fatal("相同顺序用编号")
	}
	b.Order = nil
	if !PresetBefore(a, b) || PresetBefore(b, a) {
		t.Fatal("省略顺序排后")
	}
}
