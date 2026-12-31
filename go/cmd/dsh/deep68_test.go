package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDeep68RecoverSavedPage(t *testing.T) {
	cwd, home := t.TempDir(), t.TempDir()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../../../examples/spill.patch.yml")
	if err != nil {
		t.Fatal(err)
	}
	patch := filepath.Join(root, "spill.patch.yml")
	config := strings.Replace(string(data), "{cleanupPeriodDays: 0}", fmt.Sprintf("{cleanupPeriodDays: 0, root: %q}", filepath.Join(root, "archive")), 1)
	if err := os.WriteFile(patch, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(cwd, "price.go")
	if err := os.WriteFile(target, []byte("X中😀end\nXtwo\nXthree\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var step atomic.Int32
	var locator atomic.Value
	model := func(_ context.Context, in scriptInput) scriptBlock {
		n := step.Add(1)
		receipt := func(id string) string {
			r, ok := in.result(id)
			if !ok || r.IsError || len(r.Content) == 0 {
				t.Errorf("缺少回执 %s", id)
				return ""
			}
			return r.Content[0].Text
		}
		switch n {
		case 1:
			t.Log("1 只内联一行，每行最多六字节")
			return scriptCall("find", "grep", map[string]any{"pattern": "X"})
		case 2:
			first := receipt("find")
			_, suffix, ok := strings.Cut(first, "Full grep result stored at: ")
			path, _, end := strings.Cut(suffix, ". Use read with")
			if !ok || !end || !strings.Contains(first, "Found 1 of 3 matches") || strings.Contains(first, "Xthree") {
				t.Error("首屏或恢复提示不符")
				break
			}
			locator.Store(path)
			b, err := os.ReadFile(path)
			if err != nil || string(b) != "Found 3 matches\n\nprice.go\nLine 1: X中 (line truncated)\nLine 2: Xtwo\nLine 3: Xthree" {
				t.Error("恢复文件需要包含所有预览后的命中")
			}
			t.Log("2 取回路径可读，清单有三行，第一行仍按字节预览")
		case 3:
			t.Log("3 原始文件已更改，重启后按路径读清单第六行")
			return scriptCall("more", "read", map[string]any{"file_path": locator.Load(), "offset": 6, "limit": 1})
		case 4:
			if !strings.Contains(receipt("more"), "6: Line 3: Xthree") {
				t.Error("没有读到旧清单的第三条命中")
			}
			t.Log("4 读回的是先前的命中，再对当前项目做一次检索")
			return scriptCall("live", "grep", map[string]any{"pattern": "X"})
		case 5:
			if receipt("live") != "No matches found" {
				t.Error("当前项目里不应再有 X")
			}
			t.Log("5 实时搜索无命中。旧定位信息不能证明文件当前状态")
		default:
			t.Error("额外的模型请求")
		}
		return scriptAnswer("done")
	}
	runIsolatedSDK(t, cwd, home, patch, model, func(s localScenario) { s.ask("find X") })
	if locator.Load() == nil {
		t.Fatal("没有拿到真实路径")
	}
	if err := os.WriteFile(target, []byte("changed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	runIsolatedSDK(t, cwd, home, patch, model, func(s localScenario) {
		s.call("session/resume", map[string]string{"sessionId": "desk"})
		s.ask("compare")
	})
	if step.Load() != 5 {
		t.Fatalf("期望五次请求，得到 %d", step.Load())
	}
}
