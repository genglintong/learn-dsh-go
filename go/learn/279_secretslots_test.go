package learn

import (
	"slices"
	"testing"
)

func Test279Slots(t *testing.T) {
	in := []SecretSlot{{"tray/0/wrap", false}, {"tray/1/wrap", false}, {"tray/0/wrap", true}, {"tray/0/wrap", false}}
	if !slices.Equal(SecretSlots(in), []SecretSlot{{"tray/0/wrap", true}, {"tray/1/wrap", false}}) {
		t.Fatal("只合并完全相同的位置，并保留首次位置和曾经填过的事实")
	}
	if in[0].Set {
		t.Fatal("不要修改遍历记录")
	}
}
