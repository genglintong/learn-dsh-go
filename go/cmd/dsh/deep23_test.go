package main

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"dsh-lesson/harness"
)

func TestDeep23Wake(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &sdkSession{queue: []sdkJob{{prompt: "ordinary input"}}}
		done := make(chan harness.ToolOutput, 1)
		go func() { done <- s.waitAgent(t.Context(), nil) }()
		synctest.Wait()
		select {
		case <-done:
			t.Fatal("下一回合的输入不应结束下一步等待")
		default:
		}
		s.mu.Lock()
		s.appendStepInputLocked(sdkUserMessage{ID: "m1"})
		s.mu.Unlock()
		if got := <-done; got.Text != `{"timedOut":false}` {
			t.Fatal("到达后应返回 false")
		}
		if got := s.waitAgent(t.Context(), nil); got.Text != `{"timedOut":false}` || len(s.directory.notices) != 1 {
			t.Fatal("等待不能抢走待认领消息")
		}
	})
}

func TestDeep23Expiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &sdkSession{}
		for _, n := range []float64{9999, 3600001, 10000.5} {
			if got := s.waitAgent(t.Context(), map[string]any{"timeout_ms": n}); got.Code != "WAIT_INVALID_TIMEOUT" {
				t.Fatalf("应拒绝 %v", n)
			}
		}
		for _, seconds := range []int{10, 30, 3600} {
			var args map[string]any
			if seconds != 30 {
				args = map[string]any{"timeout_ms": float64(seconds * 1000)}
			}
			start := time.Now()
			got := s.waitAgent(t.Context(), args)
			if got.Text != `{"timedOut":true}` || time.Since(start) != time.Duration(seconds)*time.Second {
				t.Fatalf("应等待 %d 秒虚拟时间", seconds)
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if got := s.waitAgent(ctx, nil); got.Code != harness.ToolAborted {
			t.Fatal("取消必须同正常到期区分")
		}
	})
}
