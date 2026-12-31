package learn

import (
	"slices"
	"testing"
)

func Test113ActivePackages(t *testing.T) {
	entries := []PluginEntry{
		{PluginID{"read", "2"}, true, "shop/a"}, {PluginID{"read", "1"}, true, "shop/b"},
		{PluginID{"read", "2"}, true, "shop/c"}, {PluginID{"hidden", "1"}, false, "shop/d"},
		{PluginID{"ask", ""}, true, "shop/e"}, {PluginID{}, true, "shop/f"},
	}
	want := []PluginID{{"ask", ""}, {"read", "1"}, {"read", "2"}}
	if got := ActivePackages(entries); !slices.Equal(got, want) {
		t.Fatalf("期望 %v，得到 %v", want, got)
	}
	if entries[0].ID.Version != "2" {
		t.Fatal("排序改变了调用方的注册表")
	}
}
