package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// TestDeep50InstructionLifecycle drives the SDK executable twice. Only the
// model is scripted. The folder, session log, request blocks and read are real.
func TestDeep50InstructionLifecycle(t *testing.T) {
	cwd, home := t.TempDir(), t.TempDir()
	nested := filepath.Join(cwd, "lib")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	put := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(cwd, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put(".git", "repo")
	put("AGENTS.md", "project-rule")
	put("lib/AGENTS.md", "first-rule")
	put("lib/price.go", "package price")
	var request atomic.Int32
	model := func(_ context.Context, in scriptInput) scriptBlock {
		n := request.Add(1)
		var rules []string
		for _, block := range in {
			if block.Type == "text" && (strings.Contains(block.Text, "nstructions from:") || strings.Contains(block.Text, "Instructions removed:")) {
				rules = append(rules, block.Text)
			}
		}
		check := func(label, marker string) {
			if len(rules) != 1 || !strings.Contains(rules[0], label) || !strings.Contains(rules[0], marker) {
				t.Errorf("请求 %d 期望 %s，实际有 %d 条说明", n, label, len(rules))
			}
		}
		switch n {
		case 1:
			check("Instructions from: AGENTS.md", "project-rule")
			if len(rules) > 0 && strings.Contains(rules[0], "first-rule") {
				t.Error("尚未触及子目录")
			}
			t.Log("1 只见项目说明，模型请求读取 lib/price.go")
			return scriptCall("one", "read", map[string]any{"file_path": "lib/price.go"})
		case 2:
			if value, ok := in.result("one"); !ok || value.IsError {
				t.Error("文件读取失败")
			}
			check("Additional instructions from: lib/AGENTS.md", "first-rule")
			t.Log("2 附加 lib 说明，和读取结果进入同一步")
		case 3:
			check("Updated instructions from: lib/AGENTS.md", "second-rule")
			t.Log("3 换进程，接着旧版发送更新")
		case 4:
			check("Instructions removed: lib/AGENTS.md", "no longer apply")
			t.Log("4 确认删除，旧说明失效")
		case 5:
			if len(rules) != 0 {
				t.Error("相同状态反复发送")
			}
			t.Log("5 文件仍未出现，不重复提醒")
		default:
			t.Error("不应因为说明单独唤醒模型")
		}
		return scriptAnswer("ok")
	}
	runIsolatedSDK(t, cwd, home, "instructions", model, func(s localScenario) { s.ask("open price") })
	put("lib/AGENTS.md", "second-rule")
	runIsolatedSDK(t, cwd, home, "instructions", model, func(s localScenario) {
		s.call("session/resume", map[string]string{"sessionId": "desk"})
		s.ask("resume")
		if err := os.Remove(filepath.Join(nested, "AGENTS.md")); err != nil {
			t.Fatal(err)
		}
		s.ask("check")
		s.ask("repeat")
	})
	if request.Load() != 5 {
		t.Fatalf("四个回合应产生五份模型请求，得到 %d", request.Load())
	}
}
