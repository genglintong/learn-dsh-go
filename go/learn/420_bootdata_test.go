package learn

import (
	"testing"
)

func Test420SnapshotTool(t *testing.T) {
	source := map[string]any{"read": true, "write": false}
	row := map[string]any{"id": "tool-fs", "config": source}
	frozen, ok := SnapshotTool(row)
	source["write"] = true
	if !ok || !frozen["read"] || frozen["write"] || len(frozen) != 2 {
		t.Fatal("启动必须保留检查过的读写值，不能按后来变化的输入启动")
	}
	for _, unsafe := range []map[string]any{
		{"insert": []any{}}, {"id": "tool-fs", "config": source, "insert": []any{}},
		{"id": "tool-fs", "config": map[string]any{"read": "true"}},
		{"id": "tool-fs", "config": map[string]any{"read": map[string]any{"__jsExpr": "flag"}}},
		{"id": "tool-fs", "config": map[string]any{"execute": true}},
		{"id": "other", "config": source},
	} {
		if _, ok := SnapshotTool(unsafe); ok {
			t.Fatal("没有拒绝结构变动、其他目标或非布尔开关")
		}
	}
}
