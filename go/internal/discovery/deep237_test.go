package discovery

import (
	"reflect"
	"testing"
)

func TestDeep237Override(t *testing.T) {
	base := Model{ID: "shop", Name: "before", ContextWindow: 8700, InputModalities: []string{"text"}}
	change := map[string]any{"name": "after", "contextWindow": 12000.0, "imagePixelBudget": "low"}
	if m, ok := applyOverride(base, change); ok || !reflect.DeepEqual(m, base) {
		t.Fatal("覆盖失败必须全量退回")
	}
	change["inputModalities"] = []any{"text", "image"}
	m, ok := applyOverride(base, change)
	if !ok || m.Name != "after" || m.ContextWindow != 12000 || m.ImagePixelBudget != "low" {
		t.Fatal("必须首先选定输入类型")
	}
	change["id"] = "other"
	if _, ok := applyOverride(base, change); ok {
		t.Fatal("禁止用覆盖改变模型身份")
	}
}
