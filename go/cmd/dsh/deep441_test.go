package main

import (
	"dsh-lesson/internal/acp"
	"encoding/json"
	"testing"
)

func TestDeep441Observe(t *testing.T) {
	var got []acp.Fields
	a := acpAgent{session: &sdkSession{id: "shop"}, notify: func(u acp.Fields) error { got = append(got, u); return nil }}
	call := sdkEvent{Type: "tool/call", Data: json.RawMessage(`{"callId":"save","name":"write","arguments":"{\"qty\":3}"}`)}
	if e := a.observe("elsewhere", call); e != nil || len(got) != 0 {
		t.Fatal("转发了另一会话的调用")
	}
	for _, event := range []sdkEvent{call, {Type: "tool/result", Data: json.RawMessage(`{"message":{"toolCallId":"save","isError":true,"content":[{"type":"text","text":"denied"}]}}`)}, {Type: "assistant/message", Data: json.RawMessage(`{"message":{"id":"m","content":[{"type":"reasoning","text":"plan"},{"type":"text","text":"answer"}]}}`)}} {
		if err := a.observe("shop", event); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 4 {
		t.Fatalf("需要四条通知，实际 %d", len(got))
	}
	for i, v := range []string{"tool_call", "tool_call_update", "agent_thought_chunk", "agent_message_chunk"} {
		if got[i]["sessionUpdate"] != v {
			t.Fatalf("通知 %d 类型不符", i)
		}
	}
	raw, ok := got[0]["rawInput"].(map[string]any)
	if !ok || raw["qty"] != float64(3) || got[0]["toolCallId"] != "save" || got[1]["toolCallId"] != "save" || got[1]["status"] != "failed" || got[2]["messageId"] != "m" || got[3]["messageId"] != "m" {
		t.Fatal("关联标识、参数或错误状态不符")
	}
}
