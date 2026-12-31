package harness

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

func TestDeep18Cut(t *testing.T) {
	raw, err := os.ReadFile("../../tests/fixtures/fork.json")
	if err != nil {
		t.Fatal(err)
	}
	var sample struct {
		Events   []json.RawMessage `json:"events"`
		Boundary int               `json:"boundary"`
	}
	if err := json.Unmarshal(raw, &sample); err != nil {
		t.Fatal(err)
	}
	for cut, want := range [][]string{
		nil, nil, {"a?", "b?", "c?"}, {"a!", "b?", "c?"}, {"a!", "b!", "c?"}, {"b!", "c?"}, nil, nil,
	} {
		sample.Boundary = cut
		data, err := json.Marshal(sample)
		if err != nil {
			t.Fatal(err)
		}
		seed, err := BuildForkSeed(data)
		if err != nil {
			t.Fatalf("切点 %d 拒绝了合法历史，错误 %v", cut, err)
		}
		var got []string
		for _, e := range seed.Events[seed.Inherited:] {
			if e["type"] != "tool/result" {
				continue
			}
			d := e["data"].(map[string]any)
			id := d["message"].(map[string]any)["toolCallId"].(string)
			switch d["error"].(map[string]string)["code"] {
			case "TOOL_OUTCOME_UNKNOWN":
				refs, ok := e["sourceEventSeqs"].([]int)
				if !ok || len(refs) != 1 || refs[0] != map[string]int{"a": 3, "b": 4}[id] {
					t.Fatalf("调用 %s 的起点错误", id)
				}
				got = append(got, id+"!")
			case "TOOL_NOT_STARTED":
				if _, ok := e["sourceEventSeqs"]; ok {
					t.Error("没有开始证据时不应编造来源")
				}
				got = append(got, id+"?")
			default:
				t.Fatal("未知补偿类型")
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("切点 %d 应补 %v，实际 %v。! 已开始，? 未见开始", cut, want, got)
		}
	}
}

func TestDeep18ReuseAndNestedTurns(t *testing.T) {
	var tail forkTail
	at := map[string]any{"turn": float64(1), "step": float64(1)}
	issue := map[string]any{"turn": float64(1), "step": float64(1), "message": map[string]any{
		"content": []any{map[string]any{"type": "tool-call", "id": "a"}}}}
	finish := map[string]any{"turn": float64(1), "step": float64(1), "message": map[string]any{"source": map[string]any{"callId": "a"}}}
	if !tail.observe(0, "turn/start", at, false) || tail.observe(1, "turn/start", at, false) {
		t.Fatal("拒绝嵌套回合")
	}
	if !tail.observe(1, "step/start", at, false) || !tail.observe(2, "assistant/message", issue, true) {
		t.Fatal("需跟踪助手提出的调用")
	}
	if tail.observe(3, "assistant/message", issue, true) {
		t.Fatal("未结算的 ID 不能再次使用")
	}
	old := tail.pending["a"]
	tail.observe(3, "tool/result", finish, false)
	if old == nil || tail.pending["a"] != old {
		t.Fatal("未追加到历史的结果不能结算")
	}
	tail.observe(4, "tool/result", finish, true)
	if !tail.observe(5, "assistant/message", issue, true) || len(tail.order) != 2 || tail.pending["a"] == old {
		t.Fatal("已结算 ID 再次使用时必须保留新身份")
	}
}
