package main

import (
	"slices"
	"testing"
)

func TestDeep270Catalog(t *testing.T) {
	r := modelLab(t)
	r.accountConfig = nil
	single := r.choices()
	if ids, _ := single["routableProviders"].([]string); !slices.Equal(ids, []string{"deepseek-official"}) {
		t.Fatal("无账户目录时仍应能选择 API 模型")
	}
	if groups, _ := single["groups"].([]any); len(groups) != 1 {
		t.Fatal("缺少模型组")
	}
	both := modelLab(t)
	options := both.choices()
	if ids, _ := options["routableProviders"].([]string); !slices.Equal(ids, []string{"deepseek-official", "deepseek-account"}) {
		t.Fatal("两个目录应按注册顺序提供")
	}
	groups := options["groups"].([]any)
	models := groups[0].(map[string]any)["models"].([]any)
	if len(models) != 2 {
		t.Fatal("同名模型不能跨提供方折叠")
	}
	reasoning := models[0].(map[string]any)["reasoning"].(map[string]any)
	if n := len(reasoning["efforts"].([]map[string]string)); n != 1 || reasoning["defaultEffort"] != "off" {
		t.Fatal("禁用思考时只允许关闭选项")
	}
}
