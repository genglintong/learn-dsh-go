package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Running this test binary a second time preserves -overlay edits and
// exercises the real stdin/stdout launcher without a Node dependency.
func TestEditorProcess(t *testing.T) {
	if os.Getenv("DSH_RECEIPT_LAB") == "local" {
		os.Exit(cli([]string{"--profile", "acp"}))
	}
}

type editorFrame struct {
	ID     json.RawMessage
	Method string
	Error  json.RawMessage
	Params struct {
		SessionID string
		Update    struct{ SessionUpdate, ToolCallID, Status string }
		ToolCall  struct{ ToolCallID string }
	}
	Result struct{ SessionID, StopReason string }
}

// Only the model is scripted. It asks for the same scoped write in all
// three runs. Its next answer depends on the actual tool result.
func editorModel(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Messages []struct{ Content scriptInput }
	}
	if json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&body) != nil || len(body.Messages) == 0 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	last := body.Messages[len(body.Messages)-1].Content
	if row, ok := last.result("save"); ok {
		label := "written"
		if row.IsError {
			label = "skipped"
		}
		sendScript(w, scriptAnswer(label))
		return
	}
	sendScript(w, scriptCall("save", "write", map[string]any{"file_path": "receipt.txt", "content": "36", "sandbox_permissions": "workspace-write", "justification": "write one receipt"}))
}

func TestEditorReceipt(t *testing.T) {
	for _, choice := range []string{"allow-once", "reject-once", "cancel"} {
		t.Run(choice, func(t *testing.T) {
			root := t.TempDir()
			cwd := filepath.Join(root, "shop")
			if err := os.Mkdir(cwd, 0700); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(cwd, "receipt.txt")
			server := httptest.NewServer(http.HandlerFunc(editorModel))
			defer server.Close()
			bin, e := os.Executable()
			if e != nil {
				t.Fatal(e)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin, "-test.run=^TestEditorProcess$")
			cmd.Dir = cwd
			cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + root, "DSH_HOME=" + filepath.Join(root, "home"), "DSH_AGENTS_HOME=" + filepath.Join(root, "agents"), "DSH_RECEIPT_LAB=local", "DSH_PERMISSION_MODE=read-only", "DSH_TELEMETRY_DISABLED=1", "DEEPSEEK_API_KEY=synthetic-fixture", "DEEPSEEK_BASE_URL=" + server.URL, "GORACE=atexit_sleep_ms=0"}
			input, e := cmd.StdinPipe()
			if e != nil {
				t.Fatal(e)
			}
			output, e := cmd.StdoutPipe()
			if e != nil {
				t.Fatal(e)
			}
			if e = cmd.Start(); e != nil {
				t.Fatal(e)
			}
			defer func() {
				input.Close()
				if t.Failed() {
					cancel()
				}
				if e := cmd.Wait(); e != nil && !t.Failed() {
					t.Fatal("ACP 进程未正常关闭", e)
				}
			}()
			type fields = map[string]any
			tx, rx := json.NewEncoder(input), json.NewDecoder(output)
			send := func(f fields) {
				t.Helper()
				f["jsonrpc"] = "2.0"
				if err := tx.Encode(f); err != nil {
					t.Fatal(err)
				}
			}
			read := func() editorFrame {
				t.Helper()
				var f editorFrame
				if err := rx.Decode(&f); err != nil {
					t.Fatal("读取 ACP 帧失败", err)
				}
				if len(f.Error) != 0 {
					t.Fatal("ACP 请求被拒绝")
				}
				return f
			}
			send(fields{"id": 1, "method": "initialize", "params": fields{"protocolVersion": 1, "clientCapabilities": fields{}}})
			if string(read().ID) != "1" {
				t.Fatal("未完成握手")
			}
			send(fields{"id": 2, "method": "session/new", "params": fields{"cwd": cwd, "mcpServers": []any{}}})
			session := read().Result.SessionID
			if session == "" {
				t.Fatal("没有取得活动会话")
			}
			send(fields{"id": 3, "method": "session/prompt", "params": fields{"sessionId": session, "prompt": []fields{{"type": "text", "text": "record"}}}})
			var trace []string
			var question json.RawMessage
			stop := ""
			for stop == "" {
				frame := read()
				p := frame.Params
				switch frame.Method {
				case "session/update":
					if p.SessionID != session {
						t.Fatal("通知送错会话")
					}
					label := p.Update.SessionUpdate
					if p.Update.Status != "" {
						if p.Update.ToolCallID != "save" {
							t.Fatal("工具编号错位")
						}
						label = p.Update.Status
					}
					trace = append(trace, label)
				case "session/request_permission":
					if p.SessionID != session || p.ToolCall.ToolCallID != "save" || len(question) > 0 {
						t.Fatal("审批错位或重复")
					}
					if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
						t.Fatal("未批准就写了文件")
					}
					question = frame.ID
					trace = append(trace, "permission")
					if choice == "cancel" {
						send(fields{"method": "session/cancel", "params": fields{"sessionId": session}})
					} else {
						send(fields{"id": question, "result": fields{"outcome": fields{"outcome": "selected", "optionId": choice}}})
					}
				case "":
					if string(frame.ID) != "3" || frame.Result.StopReason == "" {
						t.Fatal("错误的结束帧")
					}
					stop = frame.Result.StopReason
				default:
					t.Fatal("未识别的服务端请求")
				}
			}
			status := "failed"
			if choice == "allow-once" {
				status = "completed"
			}
			want := []string{"usage_update", "in_progress", "permission", status}
			reason := "end_turn"
			if choice == "cancel" {
				reason = "cancelled"
				// A stale client must not resurrect a write after cancellation.
				send(fields{"id": question, "result": fields{"outcome": fields{"outcome": "selected", "optionId": "allow-once"}}})
			} else {
				want = append(want, "agent_message_chunk", "usage_update")
			}
			if !slices.Equal(trace, want) || stop != reason {
				t.Fatalf("收到 %v · %s，期望 %v · %s", trace, stop, want, reason)
			}
			send(fields{"id": 4, "method": "session/close", "params": fields{"sessionId": session}})
			if string(read().ID) != "4" {
				t.Fatal("关闭时仍有未交付的更新")
			}
			content, err := os.ReadFile(file)
			if choice == "allow-once" {
				if err != nil || string(content) != "36" {
					t.Fatal("批准后收据不符")
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				t.Fatal("未获许可却留下收据")
			}
			t.Logf("%v → %s，收据存在 %t", trace, stop, err == nil)
		})
	}
}
