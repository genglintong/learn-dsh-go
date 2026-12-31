package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// Both SDKs here are Go processes. The scripted model sees only the final
// user-role block of each outgoing request, including tool results.
func TestDeep56SkillLifecycle(t *testing.T) {
	cwd, home := t.TempDir(), t.TempDir()
	const path = ".dsh/skills/price/SKILL.md"
	full := filepath.Join(cwd, path)
	if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, ".git"), []byte("repo"), 0600); err != nil {
		t.Fatal(err)
	}
	const raw = "---\nname: price\ndescription: sum cents\n---\ninteger-cents-only"
	if err := os.WriteFile(full, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	var request atomic.Int32
	model := func(_ context.Context, in scriptInput) scriptBlock {
		n := request.Add(1)
		count := func(fragment string) int {
			hits := 0
			for _, block := range in {
				if block.Type == "text" && strings.Contains(block.Text, fragment) {
					hits++
				}
			}
			return hits
		}
		check := func(id string, fail bool, text string) {
			result, ok := in.result(id)
			if !ok || result.IsError != fail || len(result.Content) == 0 || !strings.Contains(result.Content[0].Text, text) {
				t.Errorf("第 %d 份请求，工具 %s 的回执不符合预期", n, id)
			}
		}
		skill := func(id string) scriptBlock { return scriptCall(id, "skill", map[string]any{"name": "price"}) }
		edit := func(id string) scriptBlock {
			return scriptCall(id, "edit", map[string]any{
				"file_path": path, "old_string": "name: price", "new_string": "name: price\ndisable-model-invocation: true",
			})
		}
		switch n {
		case 1:
			if count("sum cents") != 1 || count("integer-cents-only") != 0 {
				t.Error("首次只应发送目录")
			}
			t.Log("1 只见 price 摘要，调用 skill")
			return skill("load")
		case 2:
			check("load", false, "integer-cents-only")
			t.Log("2 正文作为工具结果返回，尝试直接修改")
			return edit("blind")
		case 3:
			check("blind", true, "read")
			t.Log("3 缺少文件观察，编辑被拒绝")
		case 4:
			if count("<available_skills>") != 0 {
				t.Error("恢复后不应重发目录")
			}
			t.Log("4 重启后无重复目录，调用 read")
			return scriptCall("observe", "read", map[string]any{"file_path": path})
		case 5:
			check("observe", false, "name: price")
			t.Log("5 观察到文件版本，调用 edit 关闭模型入口")
			return edit("retire")
		case 6:
			check("retire", false, "updated")
			if count("No skills are currently available") != 1 {
				t.Error("最后一个技能撤下时需要一条替换消息")
			}
			t.Log("6 编辑回执和空目录一起返回，模型再试 skill")
			return skill("denied")
		case 7:
			check("denied", true, "not available for model invocation")
			t.Log("7 模型直接调用被拒绝")
		case 8:
			if count("<available_skills>") != 0 || count("integer-cents-only") != 1 || count("<skill_content") != 1 {
				t.Error("用户仍能直接点名，一批只注入一次")
			}
			t.Log("8 用户输入两次 /price，只追加一次正文")
		default:
			t.Error("意外的模型请求")
		}
		return scriptAnswer("ok")
	}
	runIsolatedSDK(t, cwd, home, "skills", model, func(s localScenario) { s.ask("price check") })
	if data, err := os.ReadFile(full); err != nil || string(data) != raw {
		t.Fatal("盲写不得改变文件")
	}
	runIsolatedSDK(t, cwd, home, "skills", model, func(s localScenario) {
		s.call("session/resume", map[string]string{"sessionId": "desk"})
		s.ask("update")
		s.ask("/price /price")
	})
	if request.Load() != 8 {
		t.Fatalf("三个回合需要八份请求，得到 %d", request.Load())
	}
	if data, err := os.ReadFile(full); err != nil || !strings.Contains(string(data), "disable-model-invocation: true") {
		t.Fatal("编辑未落盘")
	}
}
