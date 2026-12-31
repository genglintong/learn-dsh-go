package launcher

import (
	"strings"
	"testing"

	"dsh-lesson/internal/profile"
)

func TestDeep399Runs(t *testing.T) {
	t.Setenv("LAUNCHER_DEMO", "should-not-expand")
	cfg := Row{"api_key": "sensitive-example", "root": Row{"__jsExpr": "process.env.LAUNCHER_DEMO"}}
	tree := Tree{Entries: []Row{{"name": "one", "config": cfg}, {"name": "two"}, {"name": "three"}, {"name": "four"}},
		Origins: []Origin{{Source: "profile"}, {Source: "profile"}, {Source: "profile", Changed: []string{"home", "cli"}}, {Source: "profile"}}}
	data, e := renderGroups(tree)
	if e != nil || strings.Count(data, "# == profile\n") != 2 || strings.Count(data, "# == profile, patched by home, cli\n") != 1 {
		t.Fatal("只能合并相邻且完整标签相同的行")
	}
	if !strings.Contains(data, "!!js") || !strings.Contains(data, "[redacted]") || strings.Contains(data, "should-not-expand") || strings.Contains(data, "sensitive-example") {
		t.Error("只打印符号值并遮蔽敏感字段")
	}
	if cfg["api_key"] != "sensitive-example" {
		t.Error("脱敏不应修改原配置")
	}
	rows, err := profile.LayerRows([]byte(data))
	if err != nil || len(rows) != 4 || rows[2]["name"] != "three" || rows[3]["name"] != "four" {
		t.Error("再次解析 YAML 后顺序和行数不变")
	}
	tree.Origins = tree.Origins[:2]
	if data, e = renderGroups(tree); e == nil || data != "" {
		t.Error("来源丢失时不能把错误标签贴在另一项上")
	}
}
