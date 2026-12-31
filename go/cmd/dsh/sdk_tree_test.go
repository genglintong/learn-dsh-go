package main

import (
	"encoding/json"
	"testing"

	"dsh-lesson/internal/project"
)

func TestNestedReadOnlyRoot(t *testing.T) {
	cfg := project.Defaults()
	r := &sdkRuntime{fileConfig: &cfg}
	lead := &sdkSession{id: "lead-id", runtime: r}
	parent := &sdkSession{id: "first-id", runtime: r, child: &sdkChild{root: lead, parent: lead, parentID: lead.id, name: "price"}}
	worker := &sdkSession{id: "second-id", runtime: r, child: &sdkChild{root: lead, parent: parent, parentID: parent.id, name: "price/math"}}
	files := worker.projectFiles()
	for _, owner := range []*sdkSession{lead, parent, worker} {
		if files.Current().ReadOnly {
			t.Fatal("未限定只读时不应拒绝写入")
		}
		owner.permissions.sandbox = sdkReadOnly
		if !files.Current().ReadOnly {
			t.Fatal("漏掉只读约束", owner.agentPath())
		}
		owner.permissions.sandbox = sdkFullAccess
	}
}

func TestNestedRepeatedReadKeepsSeedCount(t *testing.T) {
	log := &sdkTimeline{native: true}
	header := []byte("{\"isSeeded\":true,\"id\":\"test\",\"version\":4}\n")
	log.readHeader(header)
	if log.deliveryHeader["seedLength"] != 0 {
		t.Fatal("标记之前计数应为零")
	}
	log.deliveryHeader["seedLength"] = 8
	log.readHeader(header)
	if log.deliveryHeader["seedLength"] != 8 {
		t.Fatal("同一份文件重读头部不应清空已经投影出的继承长度")
	}
}

func TestNestedDescriptorIdentity(t *testing.T) {
	row := func(kind, body string) sdkEventRow {
		return sdkEventRow{Event: sdkEvent{Type: kind, Data: json.RawMessage(body)}}
	}
	desc := row("subagent/descriptor", `{"version":3,"provider":"fork","mode":"continuable","label":"math"}`)
	end := row("turn/end", "{}")
	boundary := row("session/end-seed", `{"inherited":true}`)
	resume := row("session/end-seed", `{}`)
	ancestors := []sdkEventRow{desc, end, boundary, desc, end}
	for _, tc := range []struct {
		extra []sdkEventRow
		want  int
	}{
		{[]sdkEventRow{boundary, desc}, 6},
		{[]sdkEventRow{resume, desc}, -1},
		{[]sdkEventRow{desc}, -1},
		{[]sdkEventRow{boundary, desc, desc}, -1},
	} {
		if got := descriptorPosition(append(ancestors, tc.extra...)); got != tc.want {
			t.Fatalf("身份偏移 %d，期望 %d", got, tc.want)
		}
	}
}
