package main

import (
	"dsh-lesson/internal/discovery"
	"testing"
)

func TestDeep254Header(t *testing.T) {
	cfg, _ := discovery.ParseOfficial(map[string]any{"reasoningEffort": "low", "maxTokens": 2048, "models": []any{map[string]any{"id": "store", "maxTokens": 1200}}})
	p, e := discovery.NewOfficial("https://shop.invalid", cfg, "", discovery.Dependencies{})
	if e != nil {
		t.Fatal("目录初始化失败")
	}
	defer p.Close()
	catalog, _, _ := p.Catalog(t.Context())
	rt := &sdkRuntime{official: p, officialModels: catalog, provider: discovery.OfficialProvider, model: "store", deepSeek: sdkDeepSeekConfig{options: cfg}}
	s := sdkSession{runtime: rt}
	first := s.requestHeader(nil)
	if first.Config.MaxTokens != 1200 || first.Config.ReasoningEffort != "low" || first.AdapterDefaults == nil || !first.AdapterDefaults.ReasoningEffort || !first.AdapterDefaults.MaxTokens {
		t.Fatal("选择模型并分别标记默认值")
	}
	s.controls.MaxTokens = 1200
	equal := s.requestHeader(nil)
	if equal.AdapterDefaults == nil || equal.AdapterDefaults.MaxTokens || !equal.AdapterDefaults.ReasoningEffort {
		t.Fatal("数值相等，来源不同")
	}
	s.controls.ReasoningEffort = "off"
	s.controls.MaxTokens = 3360
	next := s.requestHeader(nil)
	if next.Config.MaxTokens != 3360 || next.Config.ReasoningEffort != "off" || next.AdapterDefaults != nil {
		t.Fatal("用户覆盖应当优先")
	}
	rt.model = "other"
	s.controls.MaxTokens = 0
	if s.requestHeader(nil).Config.MaxTokens != 2048 {
		t.Fatal("无模型上限时退回路线")
	}
}
