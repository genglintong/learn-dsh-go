package learn

import (
	"testing"
)

func Test283Ordinary(t *testing.T) {
	raw := map[string]string{"host": "封闭", "accent": "绿"}
	allowed := map[string]bool{"accent": true}
	if got := KeepOrdinary(raw, nil, allowed); len(got) != 1 || got["host"] != "封闭" {
		t.Fatal("移走旧的可编辑值")
	}
	if got := KeepOrdinary(raw, map[string]string{"host": "公开", "accent": "蓝"}, allowed); got["host"] != "封闭" || got["accent"] != "蓝" {
		t.Fatal("表单不能接管普通字段")
	}
	if raw["accent"] != "绿" {
		t.Fatal("保留输入快照")
	}
}
