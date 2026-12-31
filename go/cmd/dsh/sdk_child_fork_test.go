package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestChildForkCut(t *testing.T) {
	const lead = "{\"type\":\"session\"}\n"
	const done = `{"seq":0,"type":"turn/end"}
{"seq":1,"type":"plugin:x","ignorable":true,"data":{"n":9007199254740993}}
{"seq":2,"type":"turn/end"}
`
	const tail = `{"seq":3,"type":"session/title"}
{"seq":4,"type":"turn/start"}
`
	raw := []byte(lead + done + tail)
	cut, n, err := completedTurnPrefix(raw)
	if err != nil || n != 3 || !bytes.Equal(cut, []byte(done)) {
		t.Fatal("必须原样保留最后一个已结束回合及此前记录")
	}
	if got, n, err := completedTurnPrefix([]byte(lead + "{\"seq\":0,\"type\":\"turn/start\"}\n")); err != nil || len(got) != 0 || n != 0 {
		t.Fatal("第一回合没有可继承的历史")
	}
	for _, bad := range [][]byte{raw[:len(raw)-1], []byte(lead + tail), []byte(lead + "[\n")} {
		if _, _, err := completedTurnPrefix(bad); err == nil {
			t.Fatal("拒绝缺行、破损或跳号的前缀")
		}
	}
}
func TestChildForkOwner(t *testing.T) {
	row := func(kind, data string, seq int) sdkEventRow {
		return sdkEventRow{Event: sdkEvent{Seq: seq, Type: kind, Data: json.RawMessage(data)}}
	}
	end := row("turn/end", "{}", 1)
	marker := row("session/end-seed", `{"inherited":true}`, 2)
	desc := row("subagent/descriptor", `{"version":3,"mode":"continuable","provider":"fork","label":"audit"}`, 3)
	opts := sdkChildOptions{fork: true, spawn: true}
	c := sdkChild{label: "audit"}
	good := []sdkEventRow{end, marker, desc}
	if !c.verifyDescriptor(good, opts) || c.provider != "fork" || c.descriptorSeq != 3 {
		t.Fatal("合法分支描述被拒绝")
	}
	for _, bad := range [][]sdkEventRow{{end, desc}, {marker, desc}, {end, marker, desc, desc}, {end, marker, row("subagent/descriptor", `{"version":3,"mode":"continuable","provider":"spawn","label":"audit"}`, 3)}} {
		if c.verifyDescriptor(bad, opts) {
			t.Fatal("缺边界、重复身份或伪装的 spawn 不可接管")
		}
	}
	if c.verifyDescriptor(good, sdkChildOptions{spawn: true}) {
		t.Fatal("当前配置没有启用 fork")
	}
}
