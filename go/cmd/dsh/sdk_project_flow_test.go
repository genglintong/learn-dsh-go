package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A real SDK child, a real file and a controlled writer in between. Only
// exact, trusted fixtures are compiled. A model reply never selects a
// command, a test file or an arbitrary package to run.
func TestProjectRepair(t *testing.T) {
	cwd := t.TempDir()
	const broken = "package price\n\nfunc Total(q int) int { return q + 7 }\n"
	const reviewed = "// reviewed\n" + broken
	const fixed = "// reviewed\npackage price\n\nfunc Total(q int) int { return q * 7 }\n"
	path := filepath.Join(cwd, "price.go")
	put := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(cwd, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const module = "module local/price\n\ngo 1.21\n"
	const assertion = `package price
import "testing"
func TestPrice(t *testing.T){
 if Total(3)!=21{t.Fatal("bad total")}
}
`
	put("go.mod", module)
	put("price_test.go", assertion)
	put("price.go", broken)
	check := func(want string) {
		t.Helper()
		for name, expected := range map[string]string{"price.go": want, "price_test.go": assertion, "go.mod": module} {
			checkPath := filepath.Join(cwd, name)
			info, err := os.Lstat(checkPath)
			if err != nil || !info.Mode().IsRegular() {
				t.Fatal("不能编译非普通文件")
			}
			data, err := os.ReadFile(checkPath)
			if err != nil || string(data) != expected {
				t.Fatal("只允许编译本实验的固定文件")
			}
		}
		cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "price.go", "price_test.go")
		cmd.Dir = cwd
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOTOOLCHAIN=local", "GOFLAGS=")
		output, err := cmd.CombinedOutput()
		if want == broken {
			if err == nil || !strings.Contains(string(output), "bad total") {
				t.Fatal("起点应只因算错总价而失败")
			}
			t.Log("修改前，Total(3) 的独立测试失败")
		} else if err != nil {
			t.Fatal("修改后独立测试没有通过")
		}
	}
	check(broken)
	read := func(id string) scriptBlock { return scriptCall(id, "read", map[string]any{"file_path": "price.go"}) }
	edit := func(id string) scriptBlock {
		return scriptCall(id, "edit", map[string]any{"file_path": "price.go", "old_string": "q + 7", "new_string": "q * 7"})
	}
	model := func(_ context.Context, in scriptInput) scriptBlock {
		if in.has("repair-price") {
			return read("look")
		}
		if p, ok := in.result("look"); ok {
			if len(p.Content) != 1 || !strings.Contains(p.Content[0].Text, "3: func Total") {
				t.Error("应先读到第 3 行")
			}
			// Replace the file after the read but before the model's edit.
			if err := os.WriteFile(path, []byte(reviewed), 0600); err != nil {
				t.Error(err)
			}
			return edit("late")
		}
		if p, ok := in.result("late"); ok {
			if !p.IsError || len(p.Content) != 1 || !strings.Contains(p.Content[0].Text, "re-read") {
				t.Error("过期写入应明确要求重读")
			}
			return read("refresh")
		}
		if p, ok := in.result("refresh"); ok {
			if len(p.Content) != 1 || !strings.Contains(p.Content[0].Text, "1: // reviewed") {
				t.Error("第二次读取必须看到其他编辑者留下的内容")
			}
			return edit("fix")
		}
		if p, ok := in.result("fix"); ok {
			if p.IsError {
				t.Error("刚读完的版本应能编辑")
			}
			return read("verify")
		}
		if p, ok := in.result("verify"); ok {
			if len(p.Content) != 1 || !strings.Contains(p.Content[0].Text, "q * 7") {
				t.Error("改后重新读取仍然不对")
			}
			return scriptCall("note", "write", map[string]any{"file_path": "review/result.txt", "content": "ready for review\n"})
		}
		return scriptAnswer("review")
	}
	runLocalScenario(t, cwd, "files", model, func(s localScenario) {
		var order []string
		s.client.Notify = func(method string, raw json.RawMessage) {
			if method != "session.event" {
				return
			}
			var p struct {
				Event struct {
					Type string
					Data struct {
						Message struct{ ToolCallID string }
						Error   *struct{ Code string }
						Meta    struct {
							Operation string
							Diffs     []struct{ OldText, NewText string }
						}
					}
				}
			}
			if json.Unmarshal(raw, &p) != nil || p.Event.Type != "tool/result" {
				return
			}
			data := p.Event.Data
			mark := data.Message.ToolCallID
			if data.Error != nil {
				mark += "=" + data.Error.Code
			}
			order = append(order, mark)
			if mark == "fix" {
				if len(data.Meta.Diffs) != 1 || !strings.Contains(data.Meta.Diffs[0].OldText, "q + 7") || !strings.Contains(data.Meta.Diffs[0].NewText, "q * 7") {
					t.Error("应记录实际替换前后的差异")
				}
			}
			if mark == "note" && data.Meta.Operation != "create" {
				t.Error("首次写入应报告 create")
			}
		}
		s.ask("repair-price")
		if !slices.Equal(order, []string{"look", "late=FS_STALE_VERSION", "refresh", "fix", "verify", "note"}) {
			t.Fatalf("调用次序异常 %v", order)
		}
		t.Log("SDK 回执", order)
	})
	data, err := os.ReadFile(filepath.Join(cwd, "review/result.txt"))
	if err != nil || string(data) != "ready for review\n" {
		t.Fatal("缺少待验收标记")
	}
	check(fixed)
	t.Log("修改后，保留 reviewed，Total(3) = 21，独立测试通过")
}
