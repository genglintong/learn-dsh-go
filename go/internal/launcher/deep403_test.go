package launcher

import (
	"encoding/json"
	"testing"
)

// Read an emitted rule as a consumer of the exported JSON would.
func ruleObject(t *testing.T, rule Row) Row {
	t.Helper()
	b, e := json.Marshal(rule)
	var r Row
	if e != nil || json.Unmarshal(b, &r) != nil || r == nil {
		t.Fatal("条件规则必须能被独立读回")
	}
	return r
}

func TestDeep403Entry(t *testing.T) {
	carrier := ruleObject(t, entryRule("cordis:group", "entryList", true))
	if carrier["if"] == nil || carrier["then"] == nil {
		t.Fatal("缺少按名称选择规则的条件")
	}
	then := carrier["then"].(Row)
	if then["if"] == nil || then["then"] != nil || then["else"] == nil {
		t.Fatal("停用的普通载体允许不声明子配置")
	}
	dormant := then["if"].(Row)
	props := dormant["properties"].(Row)
	if props["group"].(Row)["not"].(Row)["const"] != true || dormant["required"].([]any)[0] != "disabled" {
		t.Error("抑制条件必须同时检查 disabled 存在且 group 不为真")
	}
	if then["else"].(Row)["required"].([]any)[0] != "config" {
		t.Error("活动载体要求 config")
	}
	plugin := ruleObject(t, entryRule("storage", "config2", true))["then"].(Row)
	if plugin["then"] == nil {
		t.Error("停用普通插件仍须校验显式写出的配置")
	}
	optional := ruleObject(t, entryRule("price", "config1", false))["then"].(Row)
	if optional["if"] != nil || optional["properties"] == nil {
		t.Error("可选配置应只验证存在的值")
	}
}
