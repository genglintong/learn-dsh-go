package learn

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func Test23Pending(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var box StepMailbox
		box.Post("m1")
		at := time.Now()
		expired, err := box.Wait(t.Context(), 10*time.Second)
		if err != nil || expired || time.Since(at) != 0 {
			t.Fatal("消息先到，应立即返回 timedOut=false")
		}
		box.Post("m2")
		if got := box.Claim(); !slices.Equal(got, []string{"m1", "m2"}) {
			t.Fatalf("Wait 抢走消息，实际认领 %v", got)
		}
		if len(box.Claim()) != 0 {
			t.Fatal("同一批不应认领两次")
		}
	})
}

func Test23Arrival(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var box StepMailbox
		done := make(chan bool, 1)
		go func() { expired, err := box.Wait(t.Context(), time.Hour); done <- !expired && err == nil }()
		synctest.Wait() // the waiter is blocked; no real timer or arbitrary sleep
		select {
		case <-done:
			t.Fatal("还没有输入，等待者却已返回")
		default:
		}
		box.Post("m3")
		if !<-done || !slices.Equal(box.Claim(), []string{"m3"}) {
			t.Fatal("到达后应唤醒，下一步仍能认领 m3")
		}
		at := time.Now()
		expired, err := box.Wait(t.Context(), 10*time.Second)
		if err != nil || !expired || time.Since(at) != 10*time.Second {
			t.Fatal("上一轮的信号不能让空队列提前返回")
		}
		t.Log("先等后到已唤醒，下一次空等走完 10 秒虚拟时间")
	})
}

func Test23Cancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var box StepMailbox
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() { _, err := box.Wait(ctx, time.Minute); done <- err }()
		synctest.Wait()
		cancel()
		if !errors.Is(<-done, context.Canceled) {
			t.Fatal("取消不能伪装成计时到期")
		}
		box.Post("after")
		if !slices.Equal(box.Claim(), []string{"after"}) {
			t.Fatal("取消等待不应关掉收件箱")
		}
	})
}
