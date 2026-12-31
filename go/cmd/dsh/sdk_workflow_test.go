package main

import (
	"context"
	"encoding/json"
	"slices"
	"sync/atomic"
	"testing"
)

// Drive an actual SDK process and two actual child sessions. Only the model
// replies are scripted. One child must repair its own answer before returning.
func TestWorkflowOrder(t *testing.T) {
	const script = `phase("quote");
const schema={type:"object",properties:{n:{type:"integer"}},required:["n"],additionalProperties:false};
const [price,qty]=await pipeline(["price","qty"],
  field=>agent(field,{schema}),report=>report.n);
return price * qty;`
	var requests atomic.Int32
	runLocalScenario(t, t.TempDir(), "workflow", func(_ context.Context, in scriptInput) scriptBlock {
		requests.Add(1)
		if in.has("total") {
			return scriptCall("order", "workflow", map[string]any{"script": script, "meta": map[string]any{"name": "order", "description": "Compute the total"}})
		}
		if in.has("qty") {
			return scriptCall("count", "structured_output", map[string]any{"n": 6})
		}
		if in.has("price") {
			return scriptCall("quoted", "structured_output", map[string]any{"n": "7"})
		}
		if r, ok := in.result("quoted"); ok {
			if !r.IsError {
				t.Error("价格必须是整数")
			}
			return scriptCall("fixed", "structured_output", map[string]any{"n": 7})
		}
		r, ok := in.result("order")
		if !ok || r.IsError || len(r.Content) != 1 || r.Content[0].Text != "workflow \"order\" completed (2 agents).\nReturn value:\n42" {
			t.Error("父会话应只收到一次总价 42")
		}
		return scriptAnswer("done")
	}, func(s localScenario) {
		var run string
		var labels []string
		live := map[int]bool{}
		ended := false
		s.client.Notify = func(method string, raw json.RawMessage) {
			var msg struct {
				Event struct {
					Type string
					Data struct {
						RunID, Phase, Label, Outcome, StopReason string
						Seq                                      int
					}
				}
			}
			if method != "session.event" || json.Unmarshal(raw, &msg) != nil {
				return
			}
			d := msg.Event.Data
			switch msg.Event.Type {
			case "tool-workflow/run-start":
				if d.RunID == "" || run != "" {
					t.Error("只能登记一次工作流")
				}
				run = d.RunID
			case "tool-workflow/agent-start":
				if run == "" || run != d.RunID || live[d.Seq] || d.Phase != "quote" || ended {
					t.Error("启动顺序错误")
				}
				live[d.Seq] = true
				labels = append(labels, d.Label)
				t.Logf("第 %d 个子任务读取 %s", d.Seq, d.Label)
			case "tool-workflow/agent-end":
				if run != d.RunID || !live[d.Seq] || d.Outcome != "completed" {
					t.Error("子任务应当各自交回一个合格整数")
				}
				delete(live, d.Seq)
			case "tool-workflow/run-end":
				if run != d.RunID || d.StopReason != "completed" || len(live) != 0 || ended {
					t.Error("子任务尚未结清")
				}
				ended = true
			}
		}
		s.ask("total")
		if !ended || requests.Load() != 5 || !slices.Equal(labels, []string{"price", "qty"}) {
			t.Fatal("流程未完成", labels, requests.Load())
		}
		t.Log("单价先交字符串被拒，改交整数 7。数量为 6，父会话收到总价 42。")
	})
}
