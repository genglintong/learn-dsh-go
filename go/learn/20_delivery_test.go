package learn

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"dsh-lesson/harness"
)

func Test20Delivery(t *testing.T) {
	a := harness.NewSettlement("a", "slow", nil)
	b := harness.NewSettlement("b", "fast", nil)
	started := []harness.Activation{{Kind: "activation", Name: "a"}, {Kind: "activation", Name: "b"}}
	stop := errors.New("consumer stopped")
	normal := func(harness.Settlement) error { return nil }
	test := func(ctx context.Context, notices []harness.Settlement, handle func(harness.Settlement) error, want error) {
		t.Helper()
		in := make(chan harness.Settlement, len(notices))
		for _, n := range notices {
			in <- n
		}
		close(in)
		if got := Deliver(ctx, started, in, handle); !errors.Is(got, want) {
			t.Fatalf("应返回 %v，实际 %v", want, got)
		}
	}
	var order []string
	test(t.Context(), []harness.Settlement{b, a}, func(n harness.Settlement) error { order = append(order, n.Source.SenderSessionID); return nil }, nil)
	if !slices.Equal(order, []string{"child-b", "child-a"}) {
		t.Fatalf("两份通知都要交给父任务，实际 %v", order)
	}
	t.Log("启动 a、b → 交付 b、a")
	test(t.Context(), []harness.Settlement{a}, normal, io.ErrUnexpectedEOF)
	test(t.Context(), []harness.Settlement{a, a}, normal, ErrNotice)
	test(t.Context(), []harness.Settlement{a, b}, func(harness.Settlement) error { return stop }, stop)
	failed := harness.NewSettlement("b", "do not send", errors.New("failed"))
	if failed.Source.StopReason != "error" || len(failed.Content) != 2 {
		t.Fatal("失败时不能交付未验收的结论")
	}
	test(t.Context(), []harness.Settlement{failed, a}, normal, nil)
	for _, field := range []string{"sender", "kind", "form", "reason"} {
		bad := b
		switch field {
		case "sender":
			bad.Source.SenderSessionID = "child-c"
		case "kind":
			bad.Source.Kind = "agent-message"
		case "form":
			bad.Source.Form = "relay"
		case "reason":
			bad.Source.StopReason = "starting"
		}
		test(t.Context(), []harness.Settlement{bad, a}, func(harness.Settlement) error { t.Fatal("未知通知进入父任务", field); return nil }, ErrNotice)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if !errors.Is(Deliver(ctx, started, nil, normal), context.Canceled) {
		t.Fatal("没有响应取消")
	}
	if err := Deliver(t.Context(), nil, nil, normal); err != nil {
		t.Fatal("无人启动，立即结束", err)
	}
	dup := make(chan harness.Settlement)
	close(dup)
	if !errors.Is(Deliver(t.Context(), []harness.Activation{started[0], started[0]}, dup, normal), ErrNotice) {
		t.Fatal("重复回执")
	}
}
