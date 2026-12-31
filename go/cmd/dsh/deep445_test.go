package main

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestDeep445ClockFacts(t *testing.T) {
	var c sdkClock
	c.observe(sdkEvent{Type: "turn/start", Time: 10})
	c.observe(sdkEvent{Type: "user/message", Time: 11, Data: json.RawMessage(`{"source":{"kind":"user","clientTimeZone":"UTC"}}`)})
	c.observe(sdkEvent{Type: "user/message", Time: 12, Data: json.RawMessage(`{"source":{"kind":"time-context"}}`)})
	c.observe(sdkEvent{Type: "tool/result", Time: 18})
	c.observe(sdkEvent{Type: "request/header", Time: 19})
	if c.lastMessage != 18 || c.turnSample != 12 || c.lastSample != 12 || !slices.Equal(c.zones, []string{"UTC"}) {
		t.Fatalf("第一轮 %+v", c)
	}
	c.observe(sdkEvent{Type: "turn/end", Time: 20})
	if c.turnSample != 0 || c.lastSample != 12 || c.lastMessage != 18 {
		t.Fatal("回合边界清错字段")
	}
	c.observe(sdkEvent{Type: "turn/start", Time: 21})
	if len(c.zones) != 0 || c.lastSample != 12 {
		t.Fatal("浏览器时区不跨轮，采样记录要跨轮")
	}
}
