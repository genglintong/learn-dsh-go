package main

import (
	"encoding/json"
	"io"
	"testing"
)

func TestDeep33WriteBeforeWake(t *testing.T) {
	for _, broken := range []bool{true, false} {
		log, err := openSDKTimeline(t.TempDir(), "lead")
		if err != nil {
			t.Fatal(err)
		}
		defer log.close()
		wake := make(chan struct{})
		s := &sdkSession{timeline: log, runtime: &sdkRuntime{conn: &sdkConnection{output: json.NewEncoder(io.Discard)}}, stepReady: wake}
		if broken {
			if err := log.log.Close(); err != nil {
				t.Fatal(err)
			}
		}
		job, err := childMessage(map[string]any{"kind": "agent-message", "form": "relay", "senderSessionId": "price"}, "amount")
		if err != nil {
			t.Fatal(err)
		}
		s.mu.Lock()
		err = s.queueStepInputLocked(job.message)
		s.mu.Unlock()
		if broken {
			if err == nil || len(s.directory.notices) != 0 || s.seq != 0 {
				t.Fatal("写失败不能承诺已送达")
			}
			select {
			case <-wake:
				t.Fatal("写入失败仍然唤醒了读者")
			default:
			}
			continue
		}
		if err != nil || len(s.directory.notices) != 1 || s.seq != 1 {
			t.Fatal("成功时应保留恰好一条输入")
		}
		select {
		case <-wake:
		default:
			t.Fatal("没有唤醒等待者")
		}
		rows, err := log.read()
		if err != nil || len(rows) != 1 || rows[0].Event.Type != "agent/inbox/spliced" {
			t.Fatal("未写入收件箱日志")
		}
		var op sdkInboxSplice
		if json.Unmarshal(rows[0].Event.Data, &op) != nil || op.Target != "next-step" || len(op.Inserted) != 1 || op.Inserted[0].ID != job.message.ID {
			t.Fatal("写入的消息或目标不对")
		}
	}
}
