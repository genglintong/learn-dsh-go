package main

import (
	"dsh-lesson/internal/discovery"
	"testing"
)

func TestDeep256Context(t *testing.T) {
	cfg, err := discovery.ParseOfficial(map[string]any{"defaultContextWindow": 32768, "models": []any{map[string]any{"id": "store", "contextWindow": 8192, "systemPromptUpdate": "in-history"}, map[string]any{"id": "deepseek-flash"}}})
	if err != nil {
		t.Fatal("配置错误")
	}
	rt := sdkRuntime{deepSeek: sdkDeepSeekConfig{options: cfg, customWindow: true}, officialModels: discovery.Resolve(nil, cfg.Models, nil, 2048, discovery.Version)}
	for id, n := range map[string]int64{"store": 8192, "other": 32768, "deepseek-flash": 32768} {
		ctx := sdkRequestContext{Model: id, ContextWindow: 1048576, SystemPromptUpdate: "in-history"}
		rt.officialContext(&ctx)
		if ctx.ContextWindow != n || (ctx.SystemPromptUpdate == "in-history") != (id == "store") {
			t.Fatal("路由事实串到了替换表", id)
		}
	}
}
