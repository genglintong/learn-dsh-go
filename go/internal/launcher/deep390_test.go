package launcher

import (
	"slices"
	"testing"
)

func TestDeep390Prefix(t *testing.T) {
	for _, args := range [][]string{
		{"headless", "--patch", "a.yml", "--patch=b.yml", "--json", "--", "--dump-config"},
		{"--profile=headless", "--patch", "a.yml", "--patch=b.yml", "--json", "--", "--dump-config"},
		{"--patch=a.yml", "--profile", "headless", "--patch", "b.yml", "--json", "--", "--dump-config"},
	} {
		original := slices.Clone(args)
		r, err := Parse(args)
		if err != nil || r.Name != "headless" || r.Mode != Run || !slices.Equal(r.Patches, []string{"a.yml", "b.yml"}) || !slices.Equal(r.Args, []string{"--json", "--", "--dump-config"}) {
			t.Error("第一项应用参数出现后，余下的 --dump-config 必须保留给任务")
		}
		if !slices.Equal(args, original) {
			t.Error("调用方的参数被原地改写")
		}
	}
	r, err := Parse([]string{"shop", "--patch", "--help", "--dump-config"})
	if err != nil || r.Name != "shop" || r.Mode != Dump || !slices.Equal(r.Patches, []string{"--help"}) {
		t.Error("补丁的值可以长得像另一个开关")
	}
	for _, bad := range [][]string{{"headless", "--profile=headless"}, {"--patch=a.yml", "shop"}, {"--profile="}, {"shop", "--patch"}} {
		if _, err := Parse(bad); err == nil {
			t.Error("重复、缺位或空选择器应在打开目录前报错")
		}
	}
}
