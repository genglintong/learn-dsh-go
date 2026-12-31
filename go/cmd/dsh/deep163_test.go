package main

import (
	"encoding/json"
	"testing"
)

func TestDeep163History(t *testing.T) {
	var sample sdkToolResult
	m := &sample.Message
	m.Role = "tool"
	m.ToolCallID = "outer"
	m.Source.CallID = "outer"
	m.Source.Kind = "tool"
	a, b := "value", "limit"
	m.Content = []sdkBlock{{Type: "text", Text: &a}, {Type: "text", Text: &b}}
	data, _ := json.Marshal(sample)
	_, msg, err := readSDKToolResult(data)
	if err != nil || msg.ToolCallID != "outer" || msg.Content != "valuelimit" || len(msg.ToolContent) != 2 {
		t.Fatal("missing blocks", err)
	}
	m.Source.CallID = "inner"
	data, _ = json.Marshal(sample)
	if _, _, err := readSDKToolResult(data); err == nil {
		t.Fatal("incorrect source")
	}
	m.Source.CallID = "outer"
	m.Content[1].Text = nil
	data, _ = json.Marshal(sample)
	if _, _, err := readSDKToolResult(data); err == nil {
		t.Fatal("invalid block")
	}
}
