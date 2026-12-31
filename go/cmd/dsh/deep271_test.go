package main

import (
	"testing"
)

func TestDeep271Login(t *testing.T) {
	r := modelLab(t)
	d := r.host.defaults
	initial := d.CurrentSelection()
	if r.initializeDefaultModel() != nil || d.CurrentSelection() != initial {
		t.Fatal("配置过 API 凭据时应保留原值")
	}
	t.Setenv("DEEPSEEK_API_KEY", "")
	if err := r.initializeDefaultModel(); err != nil {
		t.Fatal("不能读取回环目录")
	}
	chosen := d.CurrentSelection()
	if chosen.Provider != "deepseek-account" || chosen.Model != "shop" || chosen.ReasoningEffort != "low" {
		t.Fatal("第一次应继承可用账户模型的建议值")
	}
	chosen.ReasoningEffort = "off"
	if d.SaveSelection(t.Context(), chosen) != nil || r.initializeDefaultModel() != nil || d.CurrentSelection() != chosen {
		t.Fatal("第二次应保留用户自己的强度")
	}
}
