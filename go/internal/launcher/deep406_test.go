package launcher

import (
	"slices"
	"testing"
)

func TestDeep406PluginTail(t *testing.T) {
	for _, argv := range [][]string{{"plugin", "--profile=shop", "why", "stock", "--profile", "audit", "--help"}, {"plugin", "--profile", "shop", "why", "stock", "--profile", "audit", "--help"}} {
		req, e := Parse(argv)
		if e != nil || req.Mode != Plugin || req.Name != "shop" || !slices.Equal(req.Args, []string{"why", "stock", "--profile", "audit", "--help"}) {
			t.Error("管理入口只读第一个选择器，why 之后一个词都不能拿走")
		}
	}
	if req, e := Parse([]string{"plugin", "-h"}); e != nil || req.Mode != PluginHelp {
		t.Error("单独请求插件帮助无需选择配置目录")
	}
	for _, args := range [][]string{{"plugin"}, {"plugin", "--profile=shop"}, {"plugin", "add", "--profile=shop"}, {"plugin", "--profile=shop", "--profile=other", "add"}, {"plugin", "--profile=desktop", "why"}} {
		if _, e := Parse(args); e == nil {
			t.Error("无效管理命令不应被转发")
		}
	}
}
