package main

import (
	"encoding/json"
	"testing"
)

func TestDeep255Control(t *testing.T) {
	for _, row := range []struct {
		raw          string
		disabled, ok bool
	}{
		{`{"reasoningEffort":"high"}`, true, false}, {`{"reasoningEffort":"off"}`, true, true}, {`{}`, true, true},
		{`{"reasoningEffort":"medium"}`, false, false}, {`{"reasoningEffort":null}`, false, false},
		{`{"maxTokens":0}`, false, false}, {`{"maxTokens":1.25}`, false, false}, {`{"maxTokens":1234,"reasoningEffort":"low"}`, false, true},
	} {
		var data map[string]json.RawMessage
		if json.Unmarshal([]byte(row.raw), &data) != nil {
			t.Fatal("夹具错误")
		}
		got, e := parseSDKControls(data, "deepseek-official", "shop", row.disabled)
		if (e == nil) != row.ok {
			t.Fatal("不正确的启动判定", row.raw)
		}
		if row.ok && got.ReasoningEffort == "" && row.raw != "{}" {
			t.Fatal("明确的强度必须保留")
		}
		if row.ok && got.ReasoningEffort == "low" && got.MaxTokens != 1234 {
			t.Fatal("显式长度被丢弃")
		}
	}
}
