package appspec

import (
	"maps"
	"testing"
)

func TestDeep443Sections(t *testing.T) {
	original := maps.Clone(Stock().Sections)
	if len(original) != 3 {
		t.Fatal("预期三段应用指导")
	}
	for key, target := range map[string]string{"schedule": "tool:schedule", "tool-schedule": "tool:schedule", "file-reference-local": "context:file-reference", "deliverable-file-references": "ui:deliverable-file-references"} {
		out := Disabled{key: true}.Sections(original)
		if len(out) != 2 || out[target] != "" {
			t.Fatalf("组件 %s 撤下后仍有不匹配的说明", key)
		}
		out["test"] = "marker"
		if !maps.Equal(original, Stock().Sections) {
			t.Fatal("不应改写共享目录")
		}
	}
}
