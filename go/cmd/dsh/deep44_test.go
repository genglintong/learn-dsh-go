package main

import (
	"encoding/json"
	"io"
	"testing"
)

func TestDeep44NoResurrection(t *testing.T) {
	log, err := openSDKTimeline(t.TempDir(), "price")
	if err != nil {
		t.Fatal(err)
	}
	defer log.close()
	child := &sdkSession{runtime: &sdkRuntime{ctx: t.Context(), conn: &sdkConnection{output: json.NewEncoder(io.Discard)}}, timeline: log, id: "price", idle: make(chan struct{})}
	child.acceptChildContext(subagentStop, []string{"no"})
	child.acceptChildContext(subagentStart, []string{"check"})
	child.acceptChildContext(subagentStart, nil)
	close(child.idle)
	child.idle = nil
	child.acceptChildContext(subagentStart, []string{"late"})
	if child.seq != 1 || len(child.directory.notices) != 1 {
		t.Fatal("活跃时收一份，结束或迟到不得写入")
	}
	msg := child.directory.notices[0]
	text, ok := msg.text()
	if !ok || text != "check" || msg.Source["kind"] != sdkHookSource {
		t.Fatal("提示必须有来源")
	}
}
