package acp

import (
	"context"
	"errors"
	"testing"
	"time"
)

type closeProbe442 struct {
	Session
	released chan struct{}
	err      error
}

func (p closeProbe442) Close() error { close(p.released); return p.err }
func TestDeep442Close(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	q := &prompt{request: "7", cancel: cancel, done: make(chan struct{})}
	probe := closeProbe442{released: make(chan struct{}), err: errors.New("flush")}
	r := &record{session: probe, inflight: q}
	result := make(chan error, 1)
	go func() { result <- r.close() }()
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-probe.released:
		t.Fatal("未取消就释放会话")
	case <-result:
		t.Fatal("未等在途请求就返回")
	case <-timer.C:
		t.Fatal("未发出取消")
	}
	select {
	case <-probe.released:
		t.Fatal("写入线程还在运行")
	default:
	}
	// The real worker must reacquire r.mu to finish. A close that waits
	// while holding that mutex would deadlock here.
	go func() { r.mu.Lock(); r.inflight = nil; r.mu.Unlock(); close(q.done) }()
	select {
	case err := <-result:
		if !errors.Is(err, probe.err) {
			t.Fatal("丢失最终写入错误")
		}
	case <-timer.C:
		t.Fatal("不能持锁等待收尾")
	}
	select {
	case <-probe.released:
	default:
		t.Fatal("未释放会话")
	}
}
