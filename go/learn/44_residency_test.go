package learn

import (
	"slices"
	"sync"
	"testing"
)

func Test44NoLateInjection(t *testing.T) {
	old := &WorkerVisit{Session: "price"}
	start := old.OnLifecycle("SubagentStart")
	hints := []string{"old"}
	if !start(hints) {
		t.Fatal("运行时应能入队")
	}
	hints[0] = "changed"
	if got := old.Claim(); len(got) != 1 || !slices.Equal(got[0], []string{"old"}) {
		t.Fatalf("旧任务 %v", got)
	}
	old.End()
	fresh := &WorkerVisit{Session: "price"}
	if start([]string{"late"}) || fresh.OnLifecycle("SubagentStop")([]string{"ignored"}) || fresh.OnLifecycle("SubagentStart")(nil) {
		t.Fatal("结束、迟到或空结果都不可发送")
	}
	if len(old.Claim()) > 0 || len(fresh.Claim()) > 0 {
		t.Fatal("同名会话不共享这条消息")
	}
}
func Test44SerializedClose(t *testing.T) {
	visit := &WorkerVisit{Session: "price"}
	done := visit.OnLifecycle("SubagentStart")
	var group sync.WaitGroup
	group.Go(visit.End)
	group.Go(func() { done([]string{"check"}) })
	group.Wait()
	if done([]string{"late"}) || len(visit.Claim()) > 1 {
		t.Fatal("关闭后又收到了消息")
	}
}
