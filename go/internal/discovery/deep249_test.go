package discovery

import (
	"slices"
	"testing"
)

func TestDeep249Models(t *testing.T) {
	inputs := []any{"image", "text"}
	cfg := []any{map[string]any{"id": "shop", "inputModalities": inputs, "maxTokens": 4096, "toolUpdate": "addition-only"}, map[string]any{"id": "silent"}}
	models, err := ParseModels(cfg)
	inputs[0] = "text"
	if err != nil || len(models) != 2 || models[0].MaxTokens != 4096 || models[0].ToolUpdate != "addition-only" || models[0].ImageTargetBytes != DefaultImageTarget || !slices.Equal(models[0].InputModalities, []string{"image", "text"}) {
		t.Fatal("缺少经过验证的独立快照")
	}
	if !slices.Equal(models[1].InputModalities, []string{"text"}) {
		t.Fatal("默认输入能力不对")
	}
	if empty, e := ParseModels([]any{}); e != nil || empty == nil || len(empty) != 0 {
		t.Fatal("显式空表应当合法")
	}
	for _, bad := range []any{nil, []any{cfg[1], cfg[1]}, []any{map[string]any{"id": "x", "inputModalities": []any{}}}, []any{map[string]any{"id": "x", "imageTargetBytes": 512}}, []any{map[string]any{"id": "x", "toolUpdate": "off"}}} {
		if _, err := ParseModels(bad); err == nil {
			t.Fatal("接受了无效声明")
		}
	}
}
