package learn

import (
	"context"
	"errors"
	"strings"
	"testing"

	"dsh-lesson/harness"
)

func Test19Spawn(t *testing.T) {
	var names harness.ChildNames
	requested := "price"
	starts := 0
	ok := func(_ context.Context, name, prompt string) error {
		starts++
		if prompt != " report 3 " || name != requested {
			t.Fatalf("启动参数 %q · %q", name, prompt)
		}
		return nil
	}
	first, err := StartChild(t.Context(), &names, &requested, " report 3 ", ok)
	if err != nil || first != (harness.Activation{Kind: "activation", Name: requested}) {
		t.Fatal("需要启动回执", first, err)
	}
	_, err = StartChild(t.Context(), &names, &requested, " report 3 ", ok)
	if !errors.Is(err, harness.Code("DUPLICATE_AGENT_NAME")) || starts != 1 {
		t.Fatalf("同名申请只应启动一次，实际 %d 次，错误 %v", starts, err)
	}
	t.Log("price 已接收 · 第二次没有启动")
	for _, invalid := range []string{"lead", "Price", "", "a/b", "1", strings.Repeat("b", 33)} {
		_, err = StartChild(t.Context(), &names, &invalid, " report 3 ", ok)
		if !errors.Is(err, harness.Code("INVALID_AGENT_NAME")) {
			t.Fatalf("非法名字 %q · %v", invalid, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := StartChild(ctx, &names, nil, " report 3 ", ok); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := StartChild(t.Context(), &names, nil, " ", ok); !errors.Is(err, ErrBlank) {
		t.Fatal(err)
	}
	var other harness.ChildNames
	if _, err = StartChild(t.Context(), &other, &requested, " report 3 ", ok); err != nil || starts != 2 {
		t.Fatal("不同父任务应独立", err)
	}
}

func Test19PendingName(t *testing.T) {
	var names harness.ChildNames
	pending := make(chan string, 1)
	release := make(chan struct{})
	failed := errors.New("cannot start")
	result := make(chan error, 1)
	go func() {
		_, err := StartChild(t.Context(), &names, nil, "slow", func(_ context.Context, name, _ string) error {
			pending <- name
			<-release
			return failed
		})
		result <- err
	}()
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	var name string
	select {
	case name = <-pending:
	case err := <-result:
		t.Fatalf("没有走到启动点 %v", err)
	}
	if name != "agent-1" {
		t.Fatal("第一个自动名字应为 agent-1", name)
	}
	ok := func(context.Context, string, string) error { return nil }
	second, err := StartChild(t.Context(), &names, nil, "fast", ok)
	if err != nil || second.Name != "agent-2" {
		t.Fatal("还没启动完的名字也被占用", second, err)
	}
	close(release)
	if err = <-result; !errors.Is(err, failed) {
		t.Fatal(err)
	}
	third, err := StartChild(t.Context(), &names, nil, "retry", ok)
	if err != nil || third.Name != name {
		t.Fatal("失败后名字应当可复用", third, err)
	}
	t.Log("占用 agent-1 → 分配 agent-2 → 失败释放 → 再用 agent-1")
}
