package launcher

import "testing"

func TestDeep404Patch(t *testing.T) {
	r := ruleObject(t, patchRule("price", "quote", "config2"))
	if r["if"] == nil || r["then"] == nil {
		t.Fatal("需要针对补丁目标的条件规则")
	}
	cond := r["if"].(Row)
	if cond["properties"].(Row)["id"].(Row)["const"] != "price" || cond["required"].([]any)[0] != "id" {
		t.Error("必须显式选择该 id")
	}
	checks := cond["allOf"].([]any)
	if checks[0].(Row)["not"].(Row)["required"].([]any)[0] != "insert" {
		t.Error("插入项不更新旧配置")
	}
	byName := checks[1].(Row)["anyOf"].([]any)
	if byName[0].(Row)["not"].(Row)["required"].([]any)[0] != "name" {
		t.Error("没有 name 时只用 id 查找")
	}
	allowed := byName[1].(Row)["properties"].(Row)["name"].(Row)["enum"].([]any)
	if len(allowed) != 2 || allowed[0] != "" || allowed[1] != "quote" {
		t.Error("允许空断言或当前插件名")
	}
	if r["then"].(Row)["properties"].(Row)["config"].(Row)["$ref"] != "#/$defs/config2" {
		t.Error("必须引用本次收集的目标定义")
	}
}
