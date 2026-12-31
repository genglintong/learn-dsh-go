package learn

import (
	"context"
	"errors"
	"testing"
)

func Test01Ask(t *testing.T) {
	calls := 0
	model := func(ctx context.Context, s string) (string, error) {
		calls++
		if ctx != t.Context() {
			t.Error("没有把请求的 context 交给模型")
		}
		return "收到「" + s + "」", nil
	}
	if _, err := Ask(t.Context(), model, " \t"); !errors.Is(err, ErrBlank) || calls != 0 {
		t.Fatalf("空输入应在调用前被拒绝，调用次数 %d，错误 %v", calls, err)
	}
	got, err := Ask(t.Context(), model, " 你好 ")
	if err != nil || got != "收到「 你好 」" || calls != 1 {
		t.Fatalf("要原样传入提示词并调用一次，得到 %q，次数 %d，错误 %v", got, calls, err)
	}
	t.Logf("模型调用 %d 次 → %s", calls, got)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Ask(ctx, model, "stop"); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatal("取消后仍发出了请求")
	}
	down := errors.New("offline")
	_, err = Ask(t.Context(), func(context.Context, string) (string, error) { return "", down }, "retry")
	if !errors.Is(err, down) {
		t.Fatal("模型错误必须传给调用方")
	}
}
