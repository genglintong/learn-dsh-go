package learn

import (
	"testing"
)

func Test302Disclosure(t *testing.T) {
	leaf := map[string]any{"name": "stock", "config": "memo", "extra": "note"}
	group := map[string]any{"group": true, "config": []map[string]any{leaf}}
	out := PublicPresetRow(group)
	children, ok := out["config"].([]map[string]any)
	if !ok || len(children) != 1 || len(children[0]) != 1 || children[0]["name"] != "stock" {
		t.Fatal("只保留结构")
	}
	children[0]["name"] = "changed"
	if leaf["name"] != "stock" {
		t.Fatal("不能改动原组合")
	}
}
