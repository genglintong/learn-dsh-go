package main

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"
)

// One execution crosses all four chapters. Sender and receiver can only move
// past their respective HTTP barriers in the order justified by SDK events.
func TestControlFlow(t *testing.T) {
	started := make(chan struct{})
	waiting := make(chan struct{})
	var startOnce, waitOnce sync.Once
	model := func(ctx context.Context, in scriptInput) scriptBlock {
		if in.has("check-again") {
			select {
			case <-waiting:
			case <-ctx.Done():
				return scriptBlock{}
			}
			return scriptAnswer("price-confirmed")
		}
		if in.has("start-job") {
			return scriptCall("start", "subagent", map[string]any{"name": "price", "description": "check price", "prompt": "slow-price"})
		}
		if in.has("slow-price") {
			startOnce.Do(func() { close(started) })
			<-ctx.Done()
			return scriptBlock{}
		}
		if _, ok := in.result("start"); ok {
			select {
			case <-started:
			case <-ctx.Done():
				return scriptBlock{}
			}
			return scriptCall("inspect", "list_agents", nil)
		}
		if r, ok := in.result("inspect"); ok {
			if len(r.Content) != 1 || !strings.Contains(r.Content[0].Text, "price [running]") {
				t.Error("名单应该显示执行中的 price")
			}
			return scriptCall("stop", "interrupt_agent", map[string]any{"agent": "price"})
		}
		if in.has("ask-again") {
			return scriptCall("follow", "send_message", map[string]any{"agent": "price", "message": "check-again"})
		}
		if _, ok := in.result("follow"); ok {
			return scriptCall("wait", "wait_agent", nil)
		}
		if r, ok := in.result("wait"); ok {
			if len(r.Content) != 1 || r.Content[0].Text != `{"timedOut":false}` || !in.has("price-confirmed") {
				t.Error("下一步应同时收到等待结果和子任务的回答")
			}
		}
		return scriptAnswer("received")
	}
	runLocalScenario(t, t.TempDir(), "control", model, func(s localScenario) {
		var ids, stops, calls, deliveries []string
		s.client.Notify = func(method string, params json.RawMessage) {
			var p struct {
				ChildSessionID, StopReason, SessionID string
				Event                                 struct {
					Type string
					Data struct {
						CallID string
						Source struct{ Kind, StopReason string }
					}
				}
			}
			if json.Unmarshal(params, &p) != nil {
				return
			}
			switch method {
			case "subagent.started":
				ids = append(ids, p.ChildSessionID)
			case "subagent.finished":
				stops = append(stops, p.StopReason)
			case "session.event":
				if p.SessionID != "desk" {
					return
				}
				switch p.Event.Type {
				case "tool/call":
					calls = append(calls, p.Event.Data.CallID)
					if p.Event.Data.CallID == "wait" {
						waitOnce.Do(func() { close(waiting) })
					}
				case "user/message":
					if p.Event.Data.Source.Kind == "subagent-settled" {
						deliveries = append(deliveries, p.Event.Data.Source.StopReason)
					}
				}
			}
		}
		s.ask("start-job")
		t.Log("第一次等待结束", calls, stops)
		s.ask("ask-again")
		if len(ids) != 2 || ids[0] == "" || ids[0] != ids[1] {
			t.Fatal("第二次应唤醒原来的 price")
		}
		if !slices.Equal(calls, []string{"start", "inspect", "stop", "follow", "wait"}) ||
			!slices.Equal(stops, []string{"aborted", "completed"}) || !slices.Equal(stops, deliveries) {
			t.Fatalf("未按预期交付，调用 %v，结束 %v，父级实际收到 %v", calls, stops, deliveries)
		}
		t.Log("同一子 ID，父级实际收到", deliveries)
	})
}
