package web

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func TestDeep105Slot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srv := &Service{Config: Default()}
		srv.PerSecond = 2
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		if !srv.reserve(ctx) || !srv.reserve(ctx) {
			t.Fatal("前两个名额应立即取得")
		}
		waiting := make(chan bool, 1)
		go func() { waiting <- srv.reserve(ctx) }()
		synctest.Wait()
		select {
		case <-waiting:
			t.Fatal("第三次调用不应穿过窗口")
		default:
		}
		stop()
		if <-waiting {
			t.Fatal("被撤销的调用不能取得名额")
		}
		if len(srv.starts) != 2 {
			t.Fatal("撤销者改变了起点记录")
		}
		before := time.Now()
		if !srv.reserve(t.Context()) || time.Since(before) != 1001*time.Millisecond {
			t.Fatal("醒来要重新判断窗口边界")
		}
	})
}
