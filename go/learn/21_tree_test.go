package learn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	start21  = `{"parentSessionId":"desk","childSessionId":"price"}`
	end21    = `{"parentSessionId":"desk","childSessionId":"price","status":"ok","stopReason":"completed"}`
	notice21 = `{"sessionId":"desk","event":{"type":"user/message","data":{"source":{"kind":"subagent-settled","senderSessionId":"price","stopReason":"completed"}}}}`
	turn21   = `{"sessionId":"desk","event":{"type":"turn/end","data":{"reason":{"kind":"completed"}}}}`
	idle21   = `{"sessionId":"desk","status":"idle"}`
)

func observe21(t *testing.T, p *TreeProof, method, params string) {
	t.Helper()
	if err := p.Observe(method, json.RawMessage(params)); err != nil {
		t.Fatalf("合法的 %s 不应失败，得到 %v", method, err)
	}
}

func Test21EarlyIdle(t *testing.T) {
	p := TreeProof{Root: "desk"}
	observe21(t, &p, "subagent.started", start21)
	observe21(t, &p, "session.event", `{"sessionId":"desk","event":{"type":"request/header","data":{"reason":"initial"}}}`)
	observe21(t, &p, "session.event", turn21)
	observe21(t, &p, "session.status", idle21)
	if !p.Idle || p.Turns != 1 || p.Pending() != 1 {
		t.Fatalf("父回合已结束，仍有 1 个子任务待交付。实际 idle=%t turns=%d pending=%d", p.Idle, p.Turns, p.Pending())
	}
	observe21(t, &p, "subagent.finished", end21)
	if !errors.Is(p.AfterWait(), ErrTreeIncomplete) || p.Pending() != 1 {
		t.Fatal("即使收到子任务结束通知，父会话也可能还没读到交付内容")
	}
	observe21(t, &p, "session.status", `{"sessionId":"desk","status":"running"}`)
	observe21(t, &p, "session.event", notice21)
	if p.Pending() != 0 || !errors.Is(p.AfterWait(), ErrTreeIncomplete) {
		t.Fatal("交付已到，父会话仍在工作")
	}
	observe21(t, &p, "session.event", turn21)
	observe21(t, &p, "session.status", idle21)
	if p.AfterWait() != nil || p.Turns != 2 {
		t.Fatal("两次父回合才把这道题做完")
	}
}

func Test21Attribution(t *testing.T) {
	p := TreeProof{Root: "desk"}
	observe21(t, &p, "subagent.started", strings.Replace(start21, "desk", "other", 1))
	observe21(t, &p, "session.event", strings.Replace(turn21, "desk", "other", 1))
	if p.Pending() != 0 || p.Turns != 0 {
		t.Fatal("不相关的会话混入了本次观察")
	}
	observe21(t, &p, "subagent.started", start21)
	observe21(t, &p, "session.event", `{"sessionId":"desk","event":{"type":"user/message","data":{"source":{"kind":"user","senderSessionId":"price"}}}}`)
	for _, bad := range []struct{ method, raw string }{
		{"subagent.started", start21}, {"subagent.finished", strings.Replace(end21, "price", "missing", 1)},
		{"session.event", strings.Replace(notice21, "price", "missing", 1)}, {"session.event", "{"},
	} {
		if !errors.Is(p.Observe(bad.method, json.RawMessage(bad.raw)), ErrTreeMismatch) {
			t.Errorf("%s 应拒绝错误归属或格式", bad.method)
		}
	}
	// Reversing delivery order is fine. Contradictory stop reasons are not.
	observe21(t, &p, "session.event", notice21)
	observe21(t, &p, "subagent.finished", strings.Replace(end21, "completed", "max-tokens", 1))
	observe21(t, &p, "session.event", turn21)
	observe21(t, &p, "session.status", idle21)
	if !errors.Is(p.AfterWait(), ErrTreeMismatch) {
		t.Fatal("子任务终点和交付说明不一致")
	}
	if !errors.Is(p.Observe("session.event", json.RawMessage(notice21)), ErrTreeMismatch) ||
		!errors.Is(p.Observe("subagent.finished", json.RawMessage(end21)), ErrTreeMismatch) {
		t.Fatal("不能重复领取")
	}
}

func Test21Partial(t *testing.T) {
	p := TreeProof{Root: "desk"}
	observe21(t, &p, "subagent.started", start21)
	observe21(t, &p, "session.event", strings.Replace(notice21, "completed", "max-tokens", 1))
	observe21(t, &p, "subagent.finished", strings.NewReplacer("completed", "max-tokens", `"ok"`, `"error"`).Replace(end21))
	observe21(t, &p, "session.event", turn21)
	observe21(t, &p, "session.status", idle21)
	if p.Pending() != 0 || !errors.Is(p.AfterWait(), ErrTreeFailed) {
		t.Fatal("任务都已结束，仍然可能有失败")
	}
}

// One real SDK process, two independent sessions, no external account.
// The stub holds the child HTTP response until the first lead idle frame.
// The release path is independent of the student's observation code.
func Test21SDKTree(t *testing.T) {
	root := t.TempDir()
	// Even the first request mentions the call ID in its directory reminder.
	workspace := filepath.Join(root, "call-price")
	if err := os.Mkdir(workspace, 0o700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "dsh")
	if err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "../cmd/dsh").Run(); err != nil {
		t.Fatal(err)
	}
	patch, err := filepath.Abs("../../examples/spawn.patch.yml")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	firstIdle := make(chan struct{})
	var release sync.Once
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body struct {
			Messages []struct {
				Role    string
				Content []struct {
					Type, Text string
					ToolUseID  string `json:"tool_use_id"`
				}
			}
		}
		if r.Method != "POST" || json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body) != nil || len(body.Messages) == 0 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		// Only the current input can advance the script. Earlier prompts,
		// assistant tool calls and directory reminders are still in history.
		latest := body.Messages[len(body.Messages)-1]
		if latest.Role != "user" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		for _, block := range latest.Content {
			switch {
			case block.Type == "tool_result" && block.ToolUseID == "call-price":
				reply21(w, "pending")
			case block.Type == "text" && block.Text == "desk-request":
				reply21(w, "")
			case block.Type == "text" && block.Text == "child-request":
				select {
				case <-firstIdle:
				case <-ctx.Done():
					return
				}
				reply21(w, "checked-price")
			case block.Type == "text" && block.Text == "checked-price":
				reply21(w, "done")
			default:
				continue
			}
			return
		}
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--profile", "sdk-minimal", "--patch", patch)
	cmd.Dir = workspace
	cmd.Env = []string{"DSH_HOME=" + root, "HOME=" + root, "DEEPSEEK_API_KEY=synthetic-fixture", "DEEPSEEK_BASE_URL=" + server.URL}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		in.Close()
		if t.Failed() {
			cancel()
		}
		if err := cmd.Wait(); err != nil && !t.Failed() {
			t.Errorf("SDK 退出失败 %v", err)
		}
	}()
	client := Connect(out, in)
	p := TreeProof{Root: "desk"}
	var observed error
	client.Notify = func(method string, raw json.RawMessage) {
		if observed == nil {
			observed = p.Observe(method, raw)
		}
		var status struct{ SessionID, Status string }
		if method == "session.status" && json.Unmarshal(raw, &status) == nil && status.SessionID == p.Root && status.Status == "idle" {
			release.Do(func() {
				t.Logf("父会话首次空闲 · 父回合 %d · 待交付 %d", p.Turns, p.Pending())
				if p.Pending() != 1 {
					t.Error("第一次 idle 应该还能看到一个未交付任务")
				}
				close(firstIdle)
			})
		}
	}
	call := func(method string, params any) {
		t.Helper()
		if _, err := client.Call(method, params); err != nil {
			t.Fatalf("%s 未成功", method)
		}
	}
	call("initialize", map[string]string{"cwd": workspace, "provider": "deepseek-official", "model": "deepseek-v4-pro"})
	call("session/prompt", map[string]any{"sessionId": p.Root, "contentBlocks": []map[string]string{{"type": "text", "text": "desk-request"}}})
	call("session/wait", map[string]string{"sessionId": p.Root})
	t.Logf("树等待返回 · 父回合 %d · 待交付 %d · HTTP 请求 %d", p.Turns, p.Pending(), calls.Load())
	if observed != nil || p.AfterWait() != nil || p.Turns != 2 || calls.Load() != 4 {
		t.Fatalf("通知错误 %v，交付检查 %v", observed, p.AfterWait())
	}
	call("shutdown", struct{}{})
}

// A Messages response with one block. The first parent request asks
// for a fresh child. Later responses contain only synthetic text.
func reply21(w http.ResponseWriter, text string) {
	w.Header().Set("Content-Type", "text/event-stream")
	send := func(kind, data string) { fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, data) }
	send("message_start", `{"type":"message_start","message":{"id":"fixture","model":"fixture-model","content":[],"usage":{"input_tokens":1}}}`)
	stop := "end_turn"
	if text == "" {
		stop = "tool_use"
		send("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"call-price","name":"subagent","input":{"description":"check price","name":"price","prompt":"child-request"}}}`)
	} else {
		send("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
		send("content_block_delta", fmt.Sprintf(`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":%q}}`, text))
	}
	send("content_block_stop", `{"type":"content_block_stop","index":0}`)
	send("message_delta", fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":%q},"usage":{"output_tokens":1}}`, stop))
	send("message_stop", `{"type":"message_stop"}`)
}
