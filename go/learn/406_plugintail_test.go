package learn

import (
	"slices"
	"testing"
)

func Test406PluginTail(t *testing.T) {
	args := []string{"--profile", "shop", "why", "stock", "--profile", "audit", "--help"}
	original := slices.Clone(args)
	name, tail, ok := PluginTail(args)
	if !ok || name != "shop" || !slices.Equal(tail, original[2:]) || !slices.Equal(args, original) {
		t.Error("why 之后的选择器与帮助都交给包管理器，调用方参数保持不变")
	}
	if name, tail, ok := PluginTail([]string{"--profile=shop", "version-exemptions"}); !ok || name != "shop" || len(tail) != 1 {
		t.Error("等号写法也要保留命令")
	}
	for _, input := range [][]string{nil, {"add", "--profile=x"}, {"--profile=shop"}, {"--profile=shop", "--profile=shop", "add"}, {"--profile", "Desktop", "add"}, {"--profile=", "why"}} {
		if _, _, ok := PluginTail(input); ok {
			t.Errorf("不能转交 %q", input)
		}
	}
}
