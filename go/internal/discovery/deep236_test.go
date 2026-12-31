package discovery

import (
	"testing"
)

func TestDeep236Layer(t *testing.T) {
	base := Builtin()[0]
	m := listed(base, Model{ID: base.ID, InputModalities: []string{"text"}, SystemPromptUpdate: "leading-only", ToolUpdate: "in-history", MaxTokens: 8192}, 2048)
	if m.MaxTokens != 2048 || m.ContextWindow != base.ContextWindow || m.ToolUpdate != "in-history" || m.SystemPromptUpdate != "" {
		t.Fatal("区分保留和显式清除")
	}
	if m.ImageTargetBytes != 0 || m.ImagePixelBudget != nil || m.Name != base.Name {
		t.Fatal("只清除失效的图像配置")
	}
	m = listed(m, Model{ID: m.ID, Name: "shop", InputModalities: []string{"image"}}, 4096)
	if m.ImageTargetBytes != DefaultImageTarget || m.Name != "shop" {
		t.Fatal("为新视觉能力补默认预算")
	}
}
