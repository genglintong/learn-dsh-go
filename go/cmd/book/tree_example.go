package main

import (
	"encoding/json"
	"errors"
	"fmt"

	"dsh-lesson/learn"
)

// Feed the Go observer synthetic frames, varying one fact at a time. No
// browser input reaches the SDK, filesystem or a provider.
func (d *example) tree(mode string) error {
	if mode == "" {
		mode = "complete"
	}
	names := map[string]string{"complete": "正常交付", "missing": "缺少交付", "mismatch": "说法矛盾", "partial": "长度截断"}
	if names[mode] == "" {
		return errors.New("unknown result")
	}
	d.Input = "desk · " + names[mode]
	d.Detail = "本机 Go 校验固定通知。切换结果，比较待交付计数和最后一步。真实 SDK 子进程见 Test21SDKTree。"
	p := learn.TreeProof{Root: "desk"}
	count := func() string { return fmt.Sprintf("父回合 %d · 待交付 %d", p.Turns, p.Pending()) }
	var fault error
	observe := func(method, data string) {
		if fault == nil {
			fault = p.Observe(method, json.RawMessage(data))
		}
	}
	observe("subagent.started", `{"parentSessionId":"desk","childSessionId":"price"}`)
	d.add("subagent.started", "登记新孩子", "subagent.started", "p.children[id] = childProgress{}", "这条通知只有父子两个标识。先记录关系，之后才能辨认是哪个孩子发来了结果。", count())
	observe("session.event", `{"sessionId":"desk","event":{"type":"request/header","data":{"reason":"initial"}}}`)
	d.add("request/header", "先识别事件", "request/header", "Data json.RawMessage", "请求头的 reason 是字符串。先留住原始字节，等看到事件类型再决定如何解码。", "reason = initial")
	const turn = `{"sessionId":"desk","event":{"type":"turn/end","data":{"reason":{"kind":"completed"}}}}`
	const idle = `{"sessionId":"desk","status":"idle"}`
	observe("session.event", turn)
	d.add("turn/end", "父回合结束", "validatedTurnEndReason", "json.Unmarshal(f.Event.Data, &end)", "这次 reason 是对象。读出 kind，记下一次父回合。它的工具只拿到了启动回执。", count())
	observe("session.status", idle)
	d.add("session.status", "第一次空闲", "session.status", `p.Idle = f.Status == "idle"`, "现在能关闭连接吗？父会话空闲了，仍有一个已启动的孩子没有交付。", count())
	reason, status := "completed", "ok"
	if mode == "partial" || mode == "mismatch" {
		reason, status = "max-tokens", "error"
	}
	observe("subagent.finished", fmt.Sprintf(`{"parentSessionId":"desk","childSessionId":"price","status":%q,"stopReason":%q}`, status, reason))
	d.add("subagent.finished", "子任务结束", "lastAssistantMessage", "child.terminal = f.StopReason", "子任务有了结论。只有看到父会话实际读取的通知，才能确认送达。", reason+" · 待交付 1")
	if mode != "missing" {
		observe("session.event", `{"sessionId":"desk","event":{"type":"turn/start","data":{}}}`)
		if mode == "mismatch" {
			reason = "completed"
		}
		observe("session.event", fmt.Sprintf(`{"sessionId":"desk","event":{"type":"user/message","data":{"source":{"kind":"subagent-settled","senderSessionId":"price","stopReason":%q}}}}`, reason))
		d.add("user/message", "核对发送者", "senderSessionId", "child.notice = source.StopReason", "来源指向 price。把交付说明和子任务终点放在同一个键下。现在两条原因相同吗？", reason+" · 待交付 0")
		observe("session.event", turn)
		observe("session.status", idle)
		d.add("session.status", "再次空闲", "notifySettlement", "p.Turns++", "交付唤醒第二轮父回合。待交付清零后，还要检查原因和执行结果。", count())
	}
	if fault != nil {
		return fault
	}
	err := p.AfterWait()
	switch {
	case mode == "complete" && err == nil:
		d.add("session/wait", "验收通过", "idleSeq", "func (p TreeProof) AfterWait", "等待回复到达。两边都记录了 completed，所有父回合也正常结束。", count())
	case mode == "partial" && errors.Is(err, learn.ErrTreeFailed):
		d.add("session/wait", "执行未成功", "info.local", "return ErrTreeFailed", "两处都记着 max-tokens。内容可能只写了一半，不能把结束当作成功。", "ErrTreeFailed")
	case mode == "mismatch" && errors.Is(err, learn.ErrTreeMismatch):
		d.add("session/wait", "两种说法冲突", "lastAssistantMessage", "child.terminal != child.notice", "两项证据都到了，但终点是 max-tokens，交付说明却是 completed。", "ErrTreeMismatch")
	case mode == "missing" && errors.Is(err, learn.ErrTreeIncomplete):
		d.add("session/wait", "模拟过早回复", "waitForTreeWork", "return ErrTreeIncomplete", "故意漏掉交付。即使收到空对象回复，客户端也能发现没有对应的父会话消息。", "ErrTreeIncomplete")
	default:
		return errors.New("bad tree proof")
	}
	return nil
}
