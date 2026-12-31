package harness

import (
	"encoding/json"
	"fmt"
	"math"
	"unicode/utf8"
)

// ForkSeed is an independent snapshot, not a new live SDK session.
type ForkSeed struct {
	Events    []map[string]any `json:"events"`
	Inherited int              `json:"inheritedEventCount"`
}

type forkCall struct {
	id         string
	turn, step int
	started    *int
}

type forkTail struct {
	turn, step int
	pending    map[string]*forkCall
	order      []*forkCall
}

func eventNumber(v any) (int, bool) {
	n, ok := v.(float64)
	return int(n), ok && n >= 0 && n <= 1<<53-1 && n == math.Trunc(n) && float64(int(n)) == n
}

// BuildForkSeed only folds the inclusive cut. Facts learned after it must
// never turn an uncertain tool call into an observed success in the child.
func BuildForkSeed(input []byte) (ForkSeed, error) {
	bad := Code("session_corrupt")
	var req map[string]any
	if !utf8.Valid(input) || json.Unmarshal(input, &req) != nil {
		return ForkSeed{}, bad
	}
	rows, ok := req["events"].([]any)
	if !ok {
		return ForkSeed{}, bad
	}
	cut := len(rows) - 1
	if v, present := req["boundary"]; present {
		cut, ok = eventNumber(v)
		if !ok || cut >= len(rows) {
			return ForkSeed{}, Code("INVALID_BOUNDARY")
		}
	}
	seed := ForkSeed{Events: make([]map[string]any, 0, cut+1), Inherited: cut + 1}
	var tail forkTail
	var stamp int
	for i, raw := range rows[:cut+1] {
		e, _ := raw.(map[string]any)
		seq, valid := eventNumber(e["seq"])
		stamp, ok = eventNumber(e["time"])
		data, _ := e["data"].(map[string]any)
		kind, _ := e["type"].(string)
		if !valid || seq != i || !ok || data == nil || kind == "" || !tail.observe(i, kind, data, e["surfaceOp"] == "append") {
			return ForkSeed{}, bad
		}
		seed.Events = append(seed.Events, e)
	}
	if cut < 0 {
		return seed, nil
	}
	push := func(kind string, data map[string]any) map[string]any {
		e := map[string]any{"type": kind, "seq": len(seed.Events), "time": stamp, "data": data}
		seed.Events = append(seed.Events, e)
		return e
	}
	push("session/end-seed", map[string]any{"inherited": true})
	if tail.turn == 0 {
		return seed, nil
	}
	// Track requests, not just IDs. A completed ID can be reused later.
	for _, call := range tail.order {
		if tail.pending[call.id] == call {
			e := push("tool/result", call.result(len(seed.Events)))
			e["surfaceOp"] = "append"
			if call.started != nil {
				e["sourceEventSeqs"] = []int{*call.started}
			}
		}
	}
	if tail.step != 0 {
		push("step/end", map[string]any{"turn": tail.turn, "step": tail.step})
	}
	push("turn/end", map[string]any{"turn": tail.turn, "reason": map[string]string{"kind": "forked"}})
	return seed, nil
}

func (t *forkTail) observe(seq int, kind string, d map[string]any, appended bool) bool {
	turn, _ := eventNumber(d["turn"])
	step, _ := eventNumber(d["step"])
	switch kind {
	case "turn/start":
		if turn == 0 || t.turn != 0 {
			return false
		}
		*t = forkTail{turn: turn}
	case "step/start":
		if turn != t.turn || turn == 0 || step == 0 || t.step != 0 {
			return false
		}
		t.step = step
		t.pending = make(map[string]*forkCall)
	case "assistant/message":
		message, _ := d["message"].(map[string]any)
		blocks, ok := message["content"].([]any)
		if !ok || t.step == 0 || turn != t.turn || step != t.step {
			return false
		}
		for _, raw := range blocks {
			block, _ := raw.(map[string]any)
			if block["type"] != "tool-call" {
				continue
			}
			id, _ := block["id"].(string)
			if id == "" || t.pending[id] != nil {
				return false
			}
			t.pending[id] = &forkCall{id: id, turn: turn, step: step}
			t.order = append(t.order, t.pending[id])
		}
	case "tool/call":
		id, _ := d["callId"].(string)
		if c := t.pending[id]; c != nil {
			c.started = &seq
		}
	case "tool/result":
		message, _ := d["message"].(map[string]any)
		source, _ := message["source"].(map[string]any)
		id, _ := source["callId"].(string)
		if c := t.pending[id]; c != nil && appended && turn == c.turn && step == c.step {
			delete(t.pending, id)
		}
	case "step/end":
		if t.step == 0 || turn != t.turn || step != t.step {
			return false
		}
		*t = forkTail{turn: t.turn}
	case "turn/end":
		if turn != t.turn || t.turn == 0 {
			return false
		}
		*t = forkTail{}
	}
	return true
}

// The two model-visible diagnostics are protocol strings from DeepSeek
// Harness 841f76d, packages/core/session/src/repair.ts. See THIRD_PARTY.md.
func (call forkCall) result(seq int) map[string]any {
	text := "The history inherited by this branch has no record of this tool call starting. The parent session may have executed it after the fork point. Decide whether to retry from the tool semantics: retry only if the operation is read-only or idempotent; if it may have side effects, first verify external state or ask the user. Do not retry blindly."
	name, code := "ToolNotStartedError", "TOOL_NOT_STARTED"
	if call.started != nil {
		text = "The history inherited by this branch records this tool call starting but does not include its result. The parent session may have completed it after the fork point. Decide whether to retry from the tool semantics: retry only if the operation is read-only or idempotent; if it may have side effects, first verify external state or ask the user. Do not retry blindly."
		name, code = "ToolOutcomeUnknownError", "TOOL_OUTCOME_UNKNOWN"
	}
	return map[string]any{
		"turn": call.turn, "step": call.step, "error": map[string]string{"name": name, "code": code},
		"message": map[string]any{
			"id": fmt.Sprintf("forked-tool-result-%s-%d", call.id, seq), "role": "tool", "toolCallId": call.id, "isError": true,
			"source":  map[string]string{"kind": "tool", "callId": call.id},
			"content": []map[string]string{{"type": "text", "text": text}},
		},
	}
}
