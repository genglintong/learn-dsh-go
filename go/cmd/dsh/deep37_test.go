package main

import (
	"dsh-lesson/harness"
	"encoding/json"
	"testing"
)

func TestDeep37RepairWithoutDispatch(t *testing.T) {
	log, err := openSDKTimeline(t.TempDir(), "repair")
	if err != nil {
		t.Fatal(err)
	}
	defer log.close()
	s := &sdkSession{timeline: log}
	at := sdkStepBoundary{Turn: 2, Step: 3}
	if _, err := s.recordEventLocked("tool/call", sdkToolCall{sdkStepBoundary: at, CallID: "write", Name: "write", Arguments: "{}"}, false, 77, 0); err != nil {
		t.Fatal(err)
	}
	calls := newSDKStepTools([]harness.ToolCall{{ID: "write"}, {ID: "done"}, {ID: "notify"}})
	calls[0].started = 1
	calls[1].settled = true
	results, err := s.repairToolResults(at, calls, 77, false)
	if err != nil || len(results) != 2 {
		t.Fatal("应只给没有结果的两项补记录", err)
	}
	if extra, err := s.repairToolResults(at, calls, 77, false); err != nil || len(extra) != 0 {
		t.Fatal("重复修复不能多写")
	}
	rows, err := log.read()
	if err != nil || len(rows) != 3 {
		t.Fatal("应有一次调用和两次修复", err)
	}
	for i, id := range []string{"write", "notify"} {
		r := rows[i+1].Event
		var data sdkToolResult
		if r.Type != "tool/result" || json.Unmarshal(r.Data, &data) != nil || data.Error == nil || !data.Message.IsError || data.Message.ToolCallID != id || results[i].ToolCallID != id {
			t.Fatal("历史和事件必须指向同一个调用")
		}
		if i == 0 && (data.Error.Code != "TOOL_OUTCOME_UNKNOWN" || len(r.SourceEventSeqs) != 1 || r.SourceEventSeqs[0] != 1) {
			t.Fatal("开始过的调用要关联起点")
		}
		if i == 1 && (data.Error.Code != "TOOL_NOT_STARTED" || len(r.SourceEventSeqs) != 0) {
			t.Fatal("未开始的调用没有来源序号")
		}
	}
}
