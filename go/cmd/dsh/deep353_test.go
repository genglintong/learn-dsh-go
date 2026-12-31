package main

import (
	"dsh-lesson/internal/plugin"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDeep353TwoFailures(t *testing.T) {
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"shop","private":true,"dsh":{"profile":{"bundles":[]}}}`), 0600); e != nil {
		t.Fatal("无法建立配置")
	}
	m, err := plugin.OpenManager(plugin.ProfileOptions{Dir: dir})
	if err != nil {
		t.Fatal("无法打开管理器")
	}
	defer m.Close()
	p := sdkPlugins{manager: m}
	q := plugin.Fields{"action": "set_plugin", "target": "include:missing"}
	if out := p.runTool(t.Context(), q); out.Code != "INVALID_ARGS" || out.ErrorName != "ToolArgsError" {
		t.Fatal("缺少 enabled 应在调用前失败")
	}
	q["enabled"] = false
	out := p.runTool(t.Context(), q)
	var receipt plugin.ToolChange
	if out.Code != "" || json.Unmarshal([]byte(out.Text), &receipt) != nil || receipt.Application != "failed" || receipt.Changed || receipt.Error == nil || receipt.Error.Code != "unknown-plugin" || receipt.NextStep == "" {
		t.Fatal("关闭不存在的行是管理失败，应该返回结果")
	}
}
