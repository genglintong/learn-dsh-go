package main

import "testing"

func TestDeep34ReturnTheSameBatch(t *testing.T) {
	a := sdkUserMessage{ID: "a", Role: "user", Source: map[string]any{"kind": "user"}}
	b := sdkUserMessage{ID: "b", Role: "user", Source: map[string]any{"kind": "user"}}
	batch := sdkClaimBatch{{message: a}, {message: b}}
	if !batch.matches([]sdkUserMessage{a, b}) {
		t.Fatal("完整归还应通过")
	}
	other := b
	other.Source = map[string]any{"kind": "agent-message"}
	changed := a
	body := "changed"
	changed.Content = []sdkBlock{{Type: "text", Text: &body}}
	for _, bad := range [][]sdkUserMessage{nil, {a}, {a, a}, {b, a}, {a, b, b}, {a, other}, {changed, b}} {
		if batch.matches(bad) {
			t.Error("不能仅核对消息数量或首个 ID")
		}
	}
	if (sdkClaimBatch{}).matches(nil) {
		t.Fatal("空批次不能成为一次归还")
	}
}
