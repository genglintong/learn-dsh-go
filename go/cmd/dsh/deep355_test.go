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

func TestDeep355ToolDesk(t *testing.T) {
	if (&sdkSession{}).pluginTool().RunCallContent == nil {
		t.Fatal("缺少实际执行入口")
	}
	root, cwd := t.TempDir(), t.TempDir()
	dir := filepath.Join(root, "profile")
	fixture := filepath.Join(root, "plugin-tools.patch.yml")
	write := func(file, text string) {
		t.Helper()
		if os.MkdirAll(filepath.Dir(file), 0700) != nil || os.WriteFile(file, []byte(text), 0600) != nil {
			t.Fatal("临时配置写入失败")
		}
	}
	write(fixture, "[]\n")
	write(filepath.Join(dir, "package.json"), `{"name":"stock-demo","private":true,"dependencies":{"fruit":"1.0.0"},"dsh":{"profile":{"bundles":["fruit"]}}}`)
	write(filepath.Join(dir, "cordis.patch.yml"), "[]\n")
	write(filepath.Join(dir, "node_modules/fruit/package.json"), `{"name":"fruit","version":"1.0.0","dsh":{"bundle":{"patch":"./rows.yml"}}}`)
	write(filepath.Join(dir, "node_modules/fruit/rows.yml"), "- insert: [{id: stock, name: 'cordis:stock'}]\n")
	var observed atomic.Int32
	model := func(_ context.Context, in scriptInput) scriptBlock {
		call := func(id, action string, fields map[string]any) scriptBlock {
			fields["action"] = action
			return scriptCall(id, "plugin_manager", fields)
		}
		if in.has("prepare") {
			return call("before", "list_plugins", map[string]any{})
		}
		if in.has("check") {
			return call("after", "list_plugins", map[string]any{})
		}
		var result struct {
			Entries []struct {
				EntryID, PatchID string
				Enabled          bool
			}
			Application, NextStep string
			Changed               bool
		}
		for _, id := range []string{"before", "off", "after"} {
			b, found := in.result(id)
			if !found {
				continue
			}
			if b.IsError || len(b.Content) == 0 || json.Unmarshal([]byte(b.Content[0].Text), &result) != nil {
				t.Error("无法解释工具结果", id)
				break
			}
			if id == "off" {
				if !result.Changed || result.Application != "restart-required" || !strings.Contains(result.NextStep, "restart") {
					t.Error("尚未生效，应提示重启")
				}
				observed.Add(1)
				t.Log("第二步，写入停用覆盖，回执要求重启")
				return scriptAnswer("restart")
			}
			for _, entry := range result.Entries {
				if entry.PatchID != "stock" {
					continue
				}
				if entry.Enabled != (id == "before") {
					t.Error("进程持有的库存状态不对")
				}
				observed.Add(1)
				if id == "before" {
					t.Log("第一步，模型列出插件，从返回行里取得准确的条目标识")
					return call("off", "set_plugin", map[string]any{"target": entry.EntryID, "enabled": false})
				}
				t.Log("第三步，另一个进程用同一份配置启动，再次列出时库存已停用")
				return scriptAnswer("done")
			}
			t.Error("找不到库存")
			break
		}
		return scriptAnswer("stop")
	}
	for _, prompt := range []string{"prepare", "check"} {
		runIsolatedSDK(t, cwd, root, fixture, model, func(s localScenario) {
			if prompt == "check" {
				s.call("session/resume", map[string]string{"sessionId": "desk"})
			}
			s.ask(prompt)
		})
	}
	if observed.Load() != 3 {
		t.Fatal("需要两次查询和一次写入")
	}
}
