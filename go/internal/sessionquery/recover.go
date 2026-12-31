package sessionquery

import (
	"dsh-lesson/internal/nativev4"
	"fmt"
)

type pending struct {
	id, name, args string
	started        int
}

// Recover validates relationships in the committed prefix. Only a persisted
// observation owns a crash suffix. A live turn may still append its own end.
func Recover(events []Object, persisted bool) ([]Object, error) {
	turn, step := 0, 0
	inTurn, inStep := false, false
	tools := map[string]*pending{}
	var order []*pending
	for i, e := range events {
		d := object(e["data"])
		kind := str(e["type"])
		t, s := integer(d["turn"]), integer(d["step"])
		sameStep := inStep && t == turn && s == step
		if integer(e["seq"]) != i || integer(e["time"]) < 0 || d == nil || kind == "" {
			return nil, corrupt
		}
		if v, ok := e["sourceEventSeqs"]; ok && len(array(v)) == 0 {
			return nil, corrupt
		}
		switch kind {
		case "turn/start":
			if inTurn || t != turn+1 {
				return nil, corrupt
			}
			inTurn, turn, step = true, t, 0
		case "step/start":
			if !inTurn || inStep || t != turn || s != step+1 {
				return nil, corrupt
			}
			inStep, step = true, s
			order = nil
		case "system/message", "developer/message", "assistant/attempt":
			if !sameStep {
				return nil, corrupt
			}
		case "user/message":
			if e["surfaceOp"] == nil || str(d["id"]) == "" || d["role"] != "user" || str(object(d["source"])["kind"]) == "" || array(d["content"]) == nil {
				return nil, corrupt
			}
		case "assistant/message":
			msg := object(d["message"])
			if !sameStep || e["surfaceOp"] == nil || msg["role"] != "assistant" || str(msg["id"]) == "" || str(object(msg["source"])["kind"]) == "" || array(msg["content"]) == nil {
				return nil, corrupt
			}
			for _, x := range array(msg["content"]) {
				block := object(x)
				if block["type"] != "tool-call" {
					continue
				}
				id := str(block["id"])
				if id == "" || tools[id] != nil {
					return nil, corrupt
				}
				tool := &pending{id, str(block["name"]), str(block["arguments"]), -1}
				tools[id] = tool
				order = append(order, tool)
			}
		case "tool/call":
			tool := tools[str(d["callId"])]
			if !sameStep || tool == nil || tool.started >= 0 || tool.name != d["name"] || tool.args != d["arguments"] {
				return nil, corrupt
			}
			tool.started = i
		case "tool/result":
			if !inTurn {
				return nil, corrupt
			}
			if e["surfaceOp"] != "append" {
				continue
			}
			msg := object(d["message"])
			id := str(msg["toolCallId"])
			tool := tools[id]
			if !sameStep || tool == nil {
				return nil, corrupt
			}
			if tool.started < 0 && (object(d["error"])["code"] != "TOOL_NOT_STARTED" || msg["isError"] != true || content(msg["content"]) != nativev4.NotStarted) {
				return nil, corrupt
			}
			delete(tools, id)
		case "step/end":
			if !sameStep || len(tools) > 0 {
				return nil, corrupt
			}
			inStep = false
		case "turn/end":
			if !inTurn || inStep || turn != t || str(object(d["reason"])["kind"]) == "" {
				return nil, corrupt
			}
			inTurn = false
		case "session/title":
			if str(d["title"]) == "" || str(object(d["source"])["kind"]) == "" || array(d["messageSeqs"]) == nil {
				return nil, corrupt
			}
		}
	}
	if !persisted || !inTurn {
		return events, nil
	}
	stamp := events[len(events)-1]["time"]
	add := func(kind string, data Object) Object {
		e := Object{"seq": len(events), "type": kind, "time": stamp, "data": data}
		events = append(events, e)
		return e
	}
	for _, tool := range order {
		if tools[tool.id] != tool {
			continue
		}
		name, code, notice := "ToolNotStartedError", "TOOL_NOT_STARTED", nativev4.NotStarted
		if tool.started >= 0 {
			name, code, notice = "ToolOutcomeUnknownError", "TOOL_OUTCOME_UNKNOWN", nativev4.OutcomeUnknown
		}
		msg := Object{"role": "tool", "toolCallId": tool.id, "isError": true, "id": fmt.Sprintf("interrupted-tool-result-%s-%d", tool.id, len(events)),
			"source": Object{"kind": "tool", "callId": tool.id}, "content": []any{Object{"type": "text", "text": notice}}}
		result := add("tool/result", Object{"turn": turn, "step": step, "message": msg, "error": Object{"name": name, "code": code}})
		result["surfaceOp"] = "append"
		if tool.started >= 0 {
			result["sourceEventSeqs"] = []any{tool.started}
		}
	}
	if inStep {
		add("step/end", Object{"turn": turn, "step": step})
	}
	add("turn/end", Object{"turn": turn, "reason": Object{"kind": "interrupted"}})
	return events, nil
}
