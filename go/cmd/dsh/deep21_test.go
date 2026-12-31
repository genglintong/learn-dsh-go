package main

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
)

// A Wait returns only after every other goroutine in the test bubble has
// blocked. There is no sleep and no dependence on the scheduler's speed.
func TestDeep21Handoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &sdkSession{idle: make(chan struct{})}
		done := make(chan error, 1)
		go func() { done <- s.wait(t.Context()) }()
		blocked := func(why string) {
			t.Helper()
			synctest.Wait()
			select {
			case err := <-done:
				t.Fatalf("%s，wait 已经提前返回 %v", why, err)
			default:
			}
		}
		blocked("父回合仍在运行")

		s.mu.Lock()
		s.children.idle = make(chan struct{})
		close(s.idle)
		s.idle = nil
		s.mu.Unlock()
		blocked("父回合已结束，子任务仍在运行")

		s.mu.Lock()
		s.idle = make(chan struct{}) // the notice woke a second lead drain
		close(s.children.idle)
		s.children.idle = nil
		s.mu.Unlock()
		blocked("子任务已交付，父会话还有一轮")

		s.mu.Lock()
		s.maintenance = make(chan struct{})
		close(s.idle)
		s.idle = nil
		s.mu.Unlock()
		blocked("压缩仍在写入")
		writeErr := errors.New("commit failed")
		s.mu.Lock()
		s.failure = writeErr
		close(s.maintenance)
		s.maintenance = nil
		s.mu.Unlock()
		if err := <-done; !errors.Is(err, writeErr) {
			t.Fatal("返回前应重新取出提交错误")
		}
	})
}

func TestDeep21Cancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &sdkSession{}
		s.children.idle = make(chan struct{})
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- s.wait(ctx) }()
		synctest.Wait()
		cancel()
		if !errors.Is(<-done, context.Canceled) {
			t.Fatal("等待者取消时应立即退出，不能伪造子任务结束")
		}
		select {
		case <-s.children.idle:
			t.Fatal("等待者没有关闭子任务通道的权限")
		default:
		}
	})
}
