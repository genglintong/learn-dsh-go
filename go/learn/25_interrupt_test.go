package learn

import (
	"context"
	"errors"
	"testing"
)

func Test25OneChild(t *testing.T) {
	parent, closeParent := context.WithCancel(t.Context())
	defer closeParent()
	price, cancelPrice := context.WithCancelCause(parent)
	defer cancelPrice(nil)
	stock, cancelStock := context.WithCancelCause(parent)
	defer cancelStock(nil)
	live := LiveTurns{Root: "desk", Cancel: map[string]context.CancelCauseFunc{"p1": cancelPrice, "s1": cancelStock}}
	if err := live.Interrupt("desk", "p1"); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(context.Cause(price), ErrParentStop) {
		t.Fatal("p1 未收到父级中断原因")
	}
	if stock.Err() != nil || parent.Err() != nil {
		t.Fatal("中断 p1 不应波及兄弟和父级")
	}
	// Completion is a separate action owned by the worker.
	if len(live.Cancel) != 2 {
		t.Fatal("发出中断请求，不能替工作者提前结算")
	}
	delete(live.Cancel, "p1")
	if err := live.Interrupt("desk", "p1"); err != nil {
		t.Fatal("已停止的任务重复中断应是空操作")
	}
	again, cancelAgain := context.WithCancelCause(parent)
	defer cancelAgain(nil)
	live.Cancel["p1"] = cancelAgain
	if again.Err() != nil {
		t.Fatal("新回合不应继承上次的取消")
	}
	t.Log("p1 收到取消，s1 仍在执行，p1 的新回合可继续")
}

func Test25Authority(t *testing.T) {
	called := 0
	live := LiveTurns{Root: "desk", Cancel: map[string]context.CancelCauseFunc{"price": func(error) { called++ }}}
	for _, pair := range [][2]string{{"desk", "desk"}, {"price", "price"}, {"stock", "price"}} {
		if err := live.Interrupt(pair[0], pair[1]); !errors.Is(err, ErrNoAuthority) || called != 0 {
			t.Fatal("自停或兄弟越权必须在调用 cancel 之前拒绝")
		}
	}
	if err := live.Interrupt("desk", "absent"); err != nil || called != 0 {
		t.Fatal("空操作不能重启旧任务")
	}
}
