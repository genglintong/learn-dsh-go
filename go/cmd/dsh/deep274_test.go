package main

import (
	"dsh-lesson/internal/profile"
	"testing"
)

func TestDeep274Follow(t *testing.T) {
	r := modelLab(t)
	if err := r.host.defaults.SaveSelection(t.Context(), profile.Selection{Provider: r.provider, Model: "tea"}); err != nil {
		t.Fatal("临时默认值保存失败")
	}
	previous := sdkModelSelection{Provider: r.provider, Model: "shop", ReasoningEffort: "off"}
	fresh, old := sdkSession{runtime: r}, sdkSession{runtime: r}
	if fresh.followDefault(false, previous) != nil || fresh.activeModel() != "tea" || fresh.controls.ReasoningEffort != "" {
		t.Fatal("新会话跟随当前配置")
	}
	if old.followDefault(true, previous) != nil || old.activeModel() != "shop" || old.controls.ReasoningEffort != "off" {
		t.Fatal("旧会话保留自己使用的模型与强度")
	}
	r.host.implicit = false
	explicit := sdkSession{runtime: r}
	if explicit.followDefault(true, previous) != nil || explicit.choice.Load() != nil {
		t.Fatal("初始化时给出的路由应继续受宿主管理")
	}
}
