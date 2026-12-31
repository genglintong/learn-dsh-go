package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDeep24Descriptor(t *testing.T) {
	const body = `{"version":3,"mode":"continuable","provider":"spawn","label":"check price"}`
	event := func(kind, raw string) sdkEventRow {
		return sdkEventRow{Event: sdkEvent{Type: kind, Data: json.RawMessage(raw)}}
	}
	first := event("subagent/descriptor", body)
	if !matchesSpawnDescriptor([]sdkEventRow{first, event("turn/start", "{}")}, "check price") {
		t.Fatal("合法首条描述被拒绝")
	}
	if matchesSpawnDescriptor(nil, "") || matchesSpawnDescriptor([]sdkEventRow{event("turn/start", "{}"), first}, "check price") {
		t.Fatal("首条记录缺少描述")
	}
	for _, wrong := range []string{strings.Replace(body, "3", "2", 1), strings.Replace(body, "price", "stock", 1),
		strings.Replace(body, "spawn", "remote", 1), strings.Replace(body, "continuable", "one-shot", 1), "{",
	} {
		if matchesSpawnDescriptor([]sdkEventRow{event("subagent/descriptor", wrong)}, "check price") {
			t.Fatal("不匹配的描述被当成了可续接子会话")
		}
	}
}

func TestDeep24Parent(t *testing.T) {
	const line = `{"type":"session","id":"p1","version":4,"cwd":"/work","createdAt":9,"origin":"subagent","parentSession":"desk","delegationDepth":1,"isSeeded":false}`
	header := []byte(line + "\n")
	if _, _, err := parseNativeGenerationFor(header, "p1", 4, "desk", 9); err != nil {
		t.Fatal(err)
	}
	if _, _, err := parseNativeSDKLog(header, "p1"); err == nil {
		t.Fatal("根入口不得直接打开子会话")
	}
	if _, _, err := parseNativeGenerationFor(header, "p1", 4, "other", 9); err == nil {
		t.Fatal("不能移花接木到另一个父会话")
	}
	if _, _, err := parseNativeGenerationFor(header, "p1", 4, "desk", 10); err == nil {
		t.Fatal("同名同 ID 仍需核对创建时间")
	}
}
