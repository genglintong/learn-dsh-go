package main

import (
	"testing"
)

func TestDeep257Selection(t *testing.T) {
	if selectionOfSDKHeader(nil) != (sdkModelSelection{}) {
		t.Fatal("空会话没有选择")
	}
	var h sdkRequestHeader
	h.Config.Provider = "deepseek-official"
	h.Config.Model = "shop"
	h.Config.ReasoningEffort = "low"
	for _, defaults := range []*sdkCallDefaults{nil, {MaxTokens: true}, {ReasoningEffort: true}} {
		h.AdapterDefaults = defaults
		s := selectionOfSDKHeader(&h)
		want := "low"
		if defaults != nil && defaults.ReasoningEffort {
			want = ""
		}
		if s.Provider != h.Config.Provider || s.Model != "shop" || s.ReasoningEffort != want || h.Config.ReasoningEffort != "low" {
			t.Fatal("只还原用户选择，不改写旧请求")
		}
	}
}
