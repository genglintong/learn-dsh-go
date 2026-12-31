package account

import (
	"context"
	"errors"
	"testing"
)

func TestDeep248Owner(t *testing.T) {
	service, e := Open(Config{})
	if e != nil {
		t.Fatal("service")
	}
	defer service.Close()
	p := &Provider{service: service}
	task, done := p.BindTask(t.Context())
	defer done()
	other, end := p.BindTask(t.Context())
	end()
	if !service.HasRunningAccountTasks() || other.Err() == nil {
		t.Fatal("只汇报仍在运行的轮次")
	}
	if _, e := service.SignOut(Client{}); e != nil || !errors.Is(context.Cause(task), ErrSignedOut) || service.HasRunningAccountTasks() {
		t.Fatal("退出必须取消等待中的工作")
	}
	fresh, finish := p.BindTask(t.Context())
	defer finish()
	if fresh.Err() != nil {
		t.Fatal("不能复用已取消的生命周期")
	}
}
