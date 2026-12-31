package learn

import (
	"context"
	"errors"
	"testing"
)

func report(_ context.Context, in []Message) (Message, error) {
	if in[len(in)-1].Role == "user" {
		return Message{Role: "assistant", Calls: reportCalls()}, nil
	}
	if len(in) != 4 || in[1].Role != "assistant" || len(in[1].Calls) != 2 || in[2].ReplyTo != "call-1" || in[3].ReplyTo != "call-2" {
		return Message{}, errors.New("second request must include assistant calls and both matching results")
	}
	return Message{Role: "assistant", Text: in[2].Text + " | " + in[3].Text}, nil
}

func Test04Loop(t *testing.T) {
	if _, err := Loop(t.Context(), ModelFunc(report), Catalog, nil, " ", 2); !errors.Is(err, ErrBlank) {
		t.Fatal("第 1 章的输入检查丢了")
	}
	n := 0
	execute := func(c Call) string { n++; return Catalog(c) }
	_, err := Loop(t.Context(), ModelFunc(report), execute, nil, "report 3", 1)
	if !errors.Is(err, ErrBudget) || n != 0 {
		t.Errorf("最后一轮没有回填机会，工具应执行 0 次，实际 %d", n)
	}
	n = 0
	out, err := Loop(t.Context(), ModelFunc(report), execute, nil, "report 3", 2)
	if err != nil || len(out) != 5 || n != 2 || out[4].Text != "catalog:ok | total:21" {
		t.Fatalf("历史 %d 条，执行 %d 次，错误 %v", len(out), n, err)
	}
	t.Log("请求 1 条 → 两个工具 → 请求 4 条 → 完整历史 5 条")
	bad := ModelFunc(func(context.Context, []Message) (Message, error) {
		calls := reportCalls()
		calls[1].ID = calls[0].ID
		return Message{Role: "assistant", Calls: calls}, nil
	})
	_, err = Loop(t.Context(), bad, execute, nil, "duplicate", 2)
	if !errors.Is(err, ErrReply) || n != 2 {
		t.Fatal("重复 ID 必须在整批执行之前拒绝")
	}
}
