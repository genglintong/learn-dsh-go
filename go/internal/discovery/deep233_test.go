package discovery

import (
	"maps"
	"slices"
	"testing"
)

func TestDeep233Messages(t *testing.T) {
	row := map[string]any{"id": "shop", "api_capabilities": map[string]any{"anthropic_messages": map[string]any{"system_prompt_update": "in-history", "tool_update": "addition-only"}}, "input_modalities": []any{"image", "audio", "image", "text"}, "context_window": float64(4096)}
	m, ok := capabilities(row)
	if !ok || m.ContextWindow != 4096 || m.ToolUpdate != "addition-only" || m.SystemPromptUpdate != "in-history" || !slices.Equal(m.InputModalities, []string{"image", "text"}) {
		t.Fatal("漏掉了远端能力")
	}
	for key, bad := range map[string]any{"api_capabilities": nil, "input_modalities": []any{"audio"}, "output_modalities": []any{"image"}, "max_output_tokens": 1.5, "context_window": 0.0} {
		copy := maps.Clone(row)
		copy[key] = bad
		if _, ok := capabilities(copy); ok {
			t.Fatal("没有检查字段", key)
		}
	}
}
