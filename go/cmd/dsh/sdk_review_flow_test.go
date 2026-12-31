package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sync/atomic"
	"testing"
)

// Each command here is a trusted literal. The new SDK process can only use
// this fixture's HOME, working directory and loopback HTTP server.
func reviewFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path, config := filepath.Join(dir, "review.yml"), filepath.Join(dir, "hooks.json")
	write := func(file string, data []byte) {
		t.Helper()
		if err := os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	group := func(matcher, command string) []any {
		return []any{map[string]any{"matcher": matcher, "hooks": []any{map[string]any{"type": "command", "command": command}}}}
	}
	hooks := map[string]any{
		"SessionStart":     group("startup", `printf '%s' '{"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":"review required"}}'`),
		"UserPromptSubmit": group("*", `printf '%s' '{"hookSpecificOutput":{"hookEventName":"UserPromptSubmit","additionalContext":"work on note"}}'`),
		"PreToolUse":       group("write", `printf '%s' '{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"allow"}}'`),
		"PostToolUse": group("write", `test "$(cat note)" = draft || exit 1
printf '%s' '{"decision":"block","reason":"review first","hookSpecificOutput":{"hookEventName":"PostToolUse","additionalContext":"check the file"}}'`),
		"Stop": group("*", `if ! test -e .checked; then
    : > .checked
    printf '%s' '{"decision":"block","reason":"verify one last time"}'
fi`),
	}
	b, err := json.Marshal(map[string]any{"hooks": hooks})
	if err != nil {
		t.Fatal(err)
	}
	write(config, b)
	base, err := os.ReadFile("../../../examples/files.patch.yml")
	if err != nil {
		t.Fatal(err)
	}
	write(path, append(base, []byte(`    - id: bash-local
      name: "@deepseek-ai/dsh-bash-local"
    - id: hooks-claude-code
      name: "@deepseek-ai/dsh-hooks-claude-code"
      config: { configPath: `+sdkJSONString(config)+" }\n")...))
	return path
}

func TestReviewBoundary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses bash")
	}
	workspace := t.TempDir()
	var count atomic.Int32
	var points, ends []string
	var steps int
	model := func(_ context.Context, in scriptInput) scriptBlock {
		switch count.Add(1) {
		case 1:
			if !in.has("review required") || !in.has("store draft") || !in.has("work on note") {
				t.Error("第一步缺少启动、用户输入或提交检查")
			}
			return scriptCall("w", "write", map[string]any{"file_path": "note", "content": "draft"})
		case 2:
			data, err := os.ReadFile(filepath.Join(workspace, "note"))
			if err != nil || string(data) != "draft" {
				t.Error("事后拦截不应擦掉文件")
			}
			r, ok := in.result("w")
			if !ok || !r.IsError || len(r.Content) != 1 || r.Content[0].Text != "review first" || !in.has("check the file") {
				t.Error("模型应只收到纠正结果与提示，原始成功信息不得混入")
			}
			t.Log("写入一次，文件保留 draft，模型收到 review first")
			return scriptAnswer("ready")
		case 3:
			if !in.has("verify one last time") || !in.has("work on note") {
				t.Error("停止时送入的提示应经过下一次输入检查")
			}
			return scriptAnswer("verified")
		}
		t.Error("出现重复执行")
		return scriptAnswer("unexpected")
	}
	runLocalScenario(t, workspace, reviewFixture(t), model, func(s localScenario) {
		s.client.Notify = func(method string, b json.RawMessage) {
			if method != "session.event" {
				return
			}
			var v struct {
				Event struct {
					Type string
					Data struct {
						Point  string
						Reason struct{ Kind string }
						Error  struct{ Code string }
						Meta   json.RawMessage
					}
				}
			}
			if json.Unmarshal(b, &v) != nil {
				return
			}
			d := v.Event.Data
			switch v.Event.Type {
			case "hook/result":
				points = append(points, d.Point)
			case "tool/result":
				if d.Error.Code != "HOOK_BLOCKED" || len(d.Meta) > 0 {
					t.Error("SDK 应发布干净的拦截结果")
				}
			case "step/start":
				steps++
			case "turn/end":
				ends = append(ends, d.Reason.Kind)
			}
		}
		s.ask("store draft")
	})
	want := []string{userPromptSubmit, preToolUse, postToolUse, userPromptSubmit, hookStop, userPromptSubmit, hookStop}
	if !reflect.DeepEqual(points, want) || !reflect.DeepEqual(ends, []string{"completed"}) || steps != 3 || count.Load() != 3 {
		t.Fatalf("检查顺序 %v，回合 %v，步骤 %d，请求 %d", points, ends, steps, count.Load())
	}
	t.Log("共 1 个回合、3 步、7 次回合内检查。启动提示先入队，结束检查只要求继续一次")
}
