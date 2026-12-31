package plugin

import (
	"testing"
	"time"
)

func TestDeep347InstallCancellation(t *testing.T) {
	q := demoManager(t)
	m := q.manager
	s := m.packages
	c, _ := s.begin(t.Context(), "first")
	must(t, s.commit(c))
	same(t, m.CancelInstall(t.Context(), "first"), "too-late")
	if c.ctx.Err() != nil {
		t.Fatal("进入应用后必须继续")
	}
	s.end("first", c, Change{}, nil)
	c, _ = s.begin(t.Context(), "retry")
	done := make(chan string, 1)
	go func() { done <- m.CancelInstall(t.Context(), "retry") }()
	select {
	case <-c.ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("没有发出取消")
	}
	select {
	case <-done:
		t.Fatal("清理完成前不能确认取消")
	default:
	}
	s.end("retry", c, Change{}, nil)
	same(t, <-done, "cancelled")
	same(t, m.CancelInstall(t.Context(), "retry"), "not-running")
}
