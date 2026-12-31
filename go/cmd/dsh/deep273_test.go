package main

import (
	"testing"
)

func TestDeep273Adopt(t *testing.T) {
	s := sdkSession{runtime: &sdkRuntime{model: "old"}}
	s.controls.MaxTokens = 123
	s.controls.ReasoningEffort = "high"
	pending := &sdkChoice{route: sdkRequestContext{Model: "new"}}
	s.nextChoice = pending
	if s.activeModel() != "old" {
		t.Fatal("在途请求使用旧路由")
	}
	s.mu.Lock()
	s.adoptChoiceLocked()
	s.mu.Unlock()
	if s.activeModel() != "new" || s.nextChoice != nil || s.choice.Load() != pending {
		t.Fatal("必须一次性转交适配器")
	}
	if s.controls.ReasoningEffort != "" || s.controls.MaxTokens != 123 {
		t.Fatal("选择要移除旧强度，保留独立输出上限")
	}
	s.controls.ReasoningEffort = "off"
	s.adoptChoiceLocked()
	if s.controls.ReasoningEffort != "off" {
		t.Fatal("已消费的选择不应再次写入")
	}
}
