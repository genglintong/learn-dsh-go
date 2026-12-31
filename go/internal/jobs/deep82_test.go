//go:build unix

package jobs

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDeep82Once(t *testing.T) {
	cfg := Default()
	cfg.Controls = true
	cfg.Grace = 100
	cfg.Poll = 15
	r := New(cfg)
	defer r.Close()
	dir := t.TempDir()
	var events []string
	owner := Owner{ID: "desk", Record: func(k string, _ any) error { events = append(events, k); return nil }}
	cmd := Command{Owner: owner, ID: "one", Kind: "bash", Program: "/bin/sh", Env: []string{"PATH=/usr/bin:/bin"}, Cwd: dir, Args: []string{"-c", "printf x >> count; while [ ! -e proceed ]; do sleep 0.02; done; printf end"}, Timeout: 80}
	out := r.Run(t.Context(), cmd)
	before, id, ok := strings.Cut(out.Text, "moved to background job ")
	id = strings.TrimSuffix(id, "]")
	if !ok || !strings.Contains(before, "after 80ms") || !strings.Contains(r.List("desk"), id+" [bash] running") {
		t.Fatal("到期必须移交持有的编号")
	}
	if err := os.WriteFile(filepath.Join(dir, "proceed"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	got := r.Read(t.Context(), "desk", id, 3000)
	if got.Text != "end\n[status: completed, exit code: 0]" {
		t.Errorf("移交后未收到原进程的收尾结果")
	}
	if b, err := os.ReadFile(filepath.Join(dir, "count")); err != nil || string(b) != "x" {
		t.Fatal("命令有副作用，必须只执行一次")
	}
	if strings.Join(events, ",") != "job/registered,job/settled" {
		t.Fatalf("事件顺序 %v", events)
	}
}

func TestDeep82CancelAndDeadline(t *testing.T) {
	c := Default()
	c.Controls = true
	c.Grace = 50
	r := New(c)
	defer r.Close()
	started := make(chan struct{})
	owner := Owner{ID: "desk", Record: func(k string, _ any) error {
		if k == "job/registered" {
			close(started)
		}
		return nil
	}}
	cmd := Command{Owner: owner, Kind: "bash", Program: "/bin/sh", Args: []string{"-c", "exec sleep 5"}, Env: []string{"PATH=/usr/bin:/bin"}, Cwd: t.TempDir(), Timeout: 3000}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan string, 1)
	go func() { done <- string(r.Run(ctx, cmd).Code) }()
	select {
	case <-started:
		cancel()
	case <-done:
		t.Fatal("命令尚未登记就返回")
	case <-time.After(2 * time.Second):
		t.Fatal("登记超时")
	}
	if <-done != "ABORTED" || r.List("desk") != "(no background jobs)" {
		t.Fatal("撤销调用不能留下后台作业")
	}
	r.cfg.NoPromotion = true
	cmd.Timeout = 60
	if out := r.Run(t.Context(), cmd); !strings.Contains(out.Text, "timed out after 60ms") {
		t.Fatal("关闭移交以后到期必须停止")
	}
}
