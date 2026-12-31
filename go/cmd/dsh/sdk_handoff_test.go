package main

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"dsh-lesson/internal/filelock"
)

// No sleep selects the cut. The child cannot finish before the lead's
// second HTTP request arrives. That request stays blocked until SIGKILL.
func TestRelayRecovery(t *testing.T) {
	space, home := t.TempDir(), t.TempDir()
	reached := make(chan struct{})
	var enter sync.Once
	var calls atomic.Int32
	model := func(ctx context.Context, in scriptInput) scriptBlock {
		calls.Add(1)
		if in.has("check-stock") {
			return scriptCall("start", "subagent", map[string]any{"name": "stock", "description": "check stock", "prompt": "inventory"})
		}
		if in.has("inventory") {
			select {
			case <-reached:
				return scriptAnswer("seventeen")
			case <-ctx.Done():
				return scriptBlock{}
			}
		}
		if _, ok := in.result("start"); ok {
			enter.Do(func() { close(reached) })
			<-ctx.Done()
			return scriptBlock{}
		}
		t.Error("原进程不应发送其他请求")
		return scriptAnswer("unexpected")
	}
	var locked, stopped bool
	var acceptedID string
	scope := map[string]string{"sessionId": "desk"}
	runIsolatedSDK(t, space, home, "control", model, func(s localScenario) {
		s.client.Notify = func(method string, raw json.RawMessage) {
			var p struct {
				SessionID string
				Event     struct {
					Type string
					Data struct {
						Target   string
						Inserted []sdkUserMessage
					}
				}
			}
			if json.Unmarshal(raw, &p) != nil {
				return
			}
			if method == "session.event" && p.SessionID == "desk" && p.Event.Type == "agent/inbox/spliced" && p.Event.Data.Target == "next-step" {
				for _, m := range p.Event.Data.Inserted {
					if m.Source["kind"] == "subagent-settled" {
						acceptedID = m.ID
					}
				}
			}
			if method != "subagent.finished" {
				return
			}
			if acceptedID == "" {
				t.Fatal("子任务结束时父级应已收到下一步通知")
			}
			path, err := findNativeSDKLog(filepath.Join(home, "sessions"), "desk", false)
			if err != nil || path == "" {
				t.Fatal("找不到父会话的日志")
			}
			release, err := nativeSDKLease(filepath.Join(filepath.Dir(path), "session.lock"))
			if err == nil {
				release()
				t.Fatal("原进程仍在写，不能接管")
			}
			if !errors.Is(err, filelock.ErrBusy) {
				t.Fatal("出错的原因应是已有写者")
			}
			locked = true
			s.kill()
			stopped = true
		}
		s.call("session/prompt", map[string]any{"sessionId": "desk", "contentBlocks": []map[string]string{{"type": "text", "text": "check-stock"}}})
		if _, err := s.client.Call("session/wait", scope); err == nil || !locked || !stopped || calls.Load() != 3 {
			t.Fatal("应该在第二次父级请求阻塞时停下进程")
		}
		t.Log("第一个进程持有写锁。库存结果已入队，父级未读，停止进程")
	})
	calls.Store(0)
	after := func(_ context.Context, in scriptInput) scriptBlock {
		calls.Add(1)
		if !in.has("seventeen") || !in.has("check-again") {
			t.Error("下一次请求必须同时包含原来的库存结果与新问题")
		}
		return scriptAnswer("confirmed")
	}
	runIsolatedSDK(t, space, home, "control", after, func(s localScenario) {
		var delivered, starts int
		s.client.Notify = func(method string, raw json.RawMessage) {
			if method == "subagent.started" {
				starts++
			}
			var p struct {
				Event struct {
					Type string
					Data struct{ ID string }
				}
			}
			if method == "session.event" && json.Unmarshal(raw, &p) == nil && p.Event.Type == "user/message" && p.Event.Data.ID == acceptedID {
				delivered++
			}
		}
		s.call("session/resume", scope)
		s.call("session/wait", scope)
		if calls.Load() != 0 {
			t.Fatal("只打开会话不应擅自执行")
		}
		s.ask("check-again")
		if calls.Load() != 1 || delivered != 1 || starts != 0 {
			t.Fatalf("请求 %d 次，交付 %d 次，重新派发 %d 次", calls.Load(), delivered, starts)
		}
		t.Log("第二个进程已接管。同一通知只进入历史一次，模型请求 1 次，重派 0 次")
	})
}
