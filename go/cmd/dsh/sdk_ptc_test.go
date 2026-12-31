package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
)

// The model requests one program. The program requests two independent reads.
// Check the durable trace separately from the result visible to the model.
func TestProgramBoundary(t *testing.T) {
	workspace := t.TempDir()
	for file, value := range map[string]string{"price.txt": "7\n", "qty.txt": "6\n"} {
		if err := os.WriteFile(filepath.Join(workspace, file), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const source = `const files = ["price.txt", "qty.txt"];
const [price, qty] = await Promise.all(files.map(file_path => tools.read({file_path})));
const first = (r: {lines: {text: string}[]}) => Number(r.lines[0].text);
inspect(first(price) * first(qty));`
	var calls atomic.Int32
	runLocalScenario(t, workspace, "ptc", func(_ context.Context, input scriptInput) scriptBlock {
		switch calls.Add(1) {
		case 1:
			if !input.has("total") {
				t.Error("第一步应当拿到 total")
			}
			return scriptCall("total", "run_code", map[string]any{"code": source, "description": "Calculate total price from two files"})
		case 2:
			r, ok := input.result("total")
			if !ok || r.IsError || len(r.Content) != 1 || r.Content[0].Text != "42\n" {
				t.Error("第二步只应看到外层调用的 42")
			}
			return scriptAnswer("done")
		default:
			t.Error("不应再调用模型")
			return scriptAnswer("stop")
		}
	}, func(s localScenario) {
		var starts, results, outer []string
		s.client.Notify = func(method string, raw json.RawMessage) {
			var m struct {
				Event struct {
					Type string
					Data struct {
						RootCallID, SubCallID, CallID string
						Arguments                     json.RawMessage
						IsError                       bool
						Message                       struct{ ToolCallID string }
					}
				}
			}
			if method != "session.event" || json.Unmarshal(raw, &m) != nil {
				return
			}
			d := m.Event.Data
			switch m.Event.Type {
			case "tool/call":
				outer = append(outer, d.CallID)
				t.Log("模型发起", d.CallID)
			case "tool/ptc-dispatch-start":
				var a struct {
					File string `json:"file_path"`
				}
				if json.Unmarshal(d.Arguments, &a) != nil || d.RootCallID != "total" {
					t.Error("调用归属或参数不正确")
				}
				starts = append(starts, d.SubCallID)
				t.Log("程序请求", d.SubCallID, a.File)
			case "tool/ptc-dispatch":
				if d.RootCallID != "total" || d.IsError {
					t.Error("读取未成功")
				}
				results = append(results, d.SubCallID)
				t.Log("宿主回填", d.SubCallID)
			case "tool/result":
				outer = append(outer, d.Message.ToolCallID)
			}
		}
		s.ask("total")
		if calls.Load() != 2 || !slices.Equal(outer, []string{"total", "total"}) || !slices.Equal(starts, []string{"total:ptc:1", "total:ptc:2"}) || !slices.Equal(starts, results) {
			t.Fatal("外层与内层记录没有各自配对", calls.Load(), outer, starts, results)
		}
		t.Log("模型只收到 total 的结果 42")
	})
}
