package main

import (
	"dsh-lesson/internal/plugin"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDeep336PluginRequest(t *testing.T) {
	r := sdkRuntime{provider: "scripted", controller: true, ctx: t.Context()}
	if _, e := r.pluginAction("pluginManager/listPlugins", nil); e == nil {
		t.Fatal("入口应默认关闭")
	}
	d := t.TempDir()
	t.Setenv("DSH_LESSON_PLUGINS", "1")
	t.Setenv("DSH_LESSON_PROFILE_DIR", d)
	if e := os.WriteFile(filepath.Join(d, "package.json"), []byte(`{"name":"shop","private":true,"dsh":{"profile":{"bundles":[]}}}`), 0600); e != nil {
		t.Fatal("初始化配置失败")
	}
	if e := r.setupPlugins(); e != nil {
		t.Fatal("未加载配置")
	}
	defer r.plugins.manager.Close()
	call := func(s string) (any, error) {
		return r.pluginAction("pluginManager/setPluginEnabled", json.RawMessage(s))
	}
	if _, e := call(`{"entryId":"unknown"}`); e == nil || e.Error() != "gateway/bad-request" {
		t.Fatal("缺少开关")
	}
	value, e := call(`{"entryId":"unknown","enabled":false}`)
	c, ok := value.(plugin.Change)
	if e != nil || !ok || c.Error == nil || c.Error.Code != "unknown-plugin" || c.Target != "" {
		t.Fatal("应接受显式关闭，且不回显未知实例")
	}
}
