package main

import (
	"dsh-lesson/internal/profile"
	"testing"
)

func TestDeep272Binding(t *testing.T) {
	r := modelLab(t)
	v := profile.Selection{Provider: r.provider, Model: "shop"}
	if _, err := r.makeChoice(v, true); err != nil {
		t.Fatal("有资格选取当前 API 模型")
	}
	v.ReasoningEffort = "low"
	if _, err := r.makeChoice(v, true); err != modelUnavailable {
		t.Fatal("此提供方已关闭思考")
	}
	v.Provider = "deepseek-account"
	c, err := r.makeChoice(v, true)
	if err != nil || c == nil || c.owner == r || c.route.Provider != v.Provider || c.effort != "low" {
		t.Fatal("同名模型要从各自的目录解析")
	}
	v.Model = "retired"
	if _, err := r.makeChoice(v, true); err != modelUnavailable {
		t.Fatal("当前目录外的模型不应可选")
	}
	if _, err := r.makeChoice(v, false); err != nil {
		t.Fatal("历史恢复不要求仍在可选列表")
	}
}
