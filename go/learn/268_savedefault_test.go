package learn

import (
	"testing"
)

func Test268Copy(t *testing.T) {
	raw := map[string]string{"provider": "api", "model": "fast", "description": "demo"}
	got, ok := CopySelection(raw)
	if !ok || len(got) != 2 || got["model"] != "fast" {
		t.Fatal("只复制公开选择")
	}
	got["model"] = "small"
	if raw["model"] != "fast" {
		t.Fatal("不应改动输入")
	}
	raw["reasoningEffort"] = "off"
	if v, ok := CopySelection(raw); !ok || v["reasoningEffort"] != "off" {
		t.Fatal("显式关闭仍是有效选择")
	}
	raw["reasoningEffort"] = ""
	if _, ok := CopySelection(raw); ok {
		t.Fatal("显式空值无效")
	}
	delete(raw, "provider")
	if _, ok := CopySelection(raw); ok {
		t.Fatal("模型名没有所属提供方")
	}
}
