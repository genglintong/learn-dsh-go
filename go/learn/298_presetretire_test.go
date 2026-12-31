package learn

import (
	"testing"
)

func Test298Collect(t *testing.T) {
	if CollectPreset(false, 0, true) || CollectPreset(true, 1, true) || CollectPreset(true, 0, false) {
		t.Fatal("过早或重复清理")
	}
	if !CollectPreset(true, 0, true) {
		t.Fatal("最后一个引用消失应回收")
	}
}
