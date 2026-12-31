package learn

import (
	"testing"
)

func Test271Login(t *testing.T) {
	models := []LoginModel{{"account", "fast", "low"}, {"account", "careful", "high"}}
	api := LoginModel{"api", "fast", "off"}
	existing := LoginModel{"account", "careful", "off"}
	if got, op := LoginSelection(true, api, nil); got != api || op != "保留" {
		t.Fatal("有 API 凭据时不依赖账户目录")
	}
	if got, op := LoginSelection(false, api, nil); got != api || op != "无可用模型" {
		t.Fatal("空目录时保留原值并报告失败")
	}
	if got, op := LoginSelection(false, existing, models); got != existing || op != "保留" {
		t.Fatal("仍可用时保留显式强度")
	}
	if got, op := LoginSelection(false, api, models); got != models[0] || op != "保存" {
		t.Fatal("不同提供方的同名模型不等价")
	}
}
