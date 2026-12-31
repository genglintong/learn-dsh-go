package learn

import (
	"testing"
)

func Test300Fold(t *testing.T) {
	if FoldPreset("store", nil) != "store" {
		t.Fatal("空记录保留会话头")
	}
	events := []PresetEvent{{"selected", "gift"}, {"note", "skip"}, {"selected", "fruit"}, {"note", "old"}}
	if FoldPreset("store", events) != "fruit" {
		t.Fatal("只回放选择事件")
	}
}
