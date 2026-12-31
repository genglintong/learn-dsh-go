package learn

import (
	"testing"
)

func Test164Types(t *testing.T) {
	meta := map[string]any{"name": "", "description": "sum"}
	in := map[string]any{"meta": meta, "script": "return 42"}
	if !WorkflowFields(in) {
		t.Fatal("空串交给下一关")
	}
	meta["name"] = 7
	if WorkflowFields(in) {
		t.Fatal("名字必须是字符串")
	}
	delete(meta, "name")
	if WorkflowFields(in) || WorkflowFields(map[string]any{"script": "42"}) {
		t.Fatal("缺少字段")
	}
	meta["name"] = "order"
	in["script"] = false
	if WorkflowFields(in) {
		t.Fatal("脚本类型")
	}
}
