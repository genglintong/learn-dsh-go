package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDeep337PluginCounter(t *testing.T) {
	root, cwd := t.TempDir(), t.TempDir()
	dir := filepath.Join(root, "profile")
	write := func(name, data string) {
		t.Helper()
		file := filepath.Join(dir, name)
		if os.MkdirAll(filepath.Dir(file), 0700) != nil || os.WriteFile(file, []byte(data), 0600) != nil {
			t.Fatal("无法建立临时目录")
		}
	}
	write("package.json", `{"name":"stock-demo","private":true,"dependencies":{"fruit":"1.0.0"},"dsh":{"profile":{"bundles":["fruit"]}}}`)
	write("cordis.patch.yml", "# store\n[]\n")
	write("node_modules/fruit/package.json", `{"name":"fruit","version":"1.0.0","dsh":{"bundle":{"patch":"./rows.yml"}}}`)
	write("node_modules/fruit/rows.yml", "- insert:\n  - id: stock\n    name: cordis:stock\n    config: { memo: warehouse-b }\n")
	fixture := filepath.Join(root, "plugin-counter.patch.yml")
	if err := os.WriteFile(fixture, []byte("[]\n"), 0600); err != nil {
		t.Fatal("无法建立宿主配置")
	}
	var received atomic.Int32
	model := func(_ context.Context, inputs scriptInput) scriptBlock {
		for _, b := range inputs {
			if strings.Contains(b.Text, "<referenced-plugins>") {
				received.Add(1)
				if strings.Contains(b.Text, "warehouse-b") || strings.Contains(b.Text, root) || !strings.Contains(b.Text, `"rowId": "stock"`) {
					t.Error("摘要字段超出或缺少预期")
				}
			}
		}
		return scriptAnswer("done")
	}
	live := func(s localScenario) bool {
		t.Helper()
		data, e := s.client.Call("pluginManager/listPlugins", struct{}{})
		var list []struct {
			PatchID string `json:"patchId"`
			Enabled bool   `json:"enabled"`
		}
		if e == nil && json.Unmarshal(data, &list) == nil {
			for _, v := range list {
				if v.PatchID == "stock" {
					return v.Enabled
				}
			}
		}
		t.Fatal("缺少库存实例")
		return false
	}
	runIsolatedSDK(t, cwd, root, fixture, model, func(s localScenario) {
		if !live(s) {
			t.Fatal("初始库存未启用")
		}
		t.Log("第一步，启动时库存已启用")
		s.ask("检查 @[库存](dsh-plugin:fruit) 和 @[别名](dsh-plugin:fruit)")
		if received.Load() != 1 {
			t.Fatal("模型应只看到一份引用摘要")
		}
		t.Log("第二步，两次提到同一插件，模型只收到一份摘要")
		data, e := s.client.Call("pluginManager/setPluginEnabled", map[string]any{"entryId": "include:stock", "enabled": false})
		var r struct {
			Changed     bool
			Application string
		}
		if e != nil || json.Unmarshal(data, &r) != nil || !r.Changed || r.Application != "restart-required" || !live(s) {
			t.Fatal("磁盘和当前实例应该暂时不同")
		}
		t.Log("第三步，磁盘已写停用，旧实例仍启用，返回需要重启")
	})
	runIsolatedSDK(t, cwd, root, fixture, model, func(s localScenario) {
		if live(s) {
			t.Fatal("重启没有读取停用覆盖")
		}
		t.Log("第四步，启动新进程，库存已停用")
	})
}
