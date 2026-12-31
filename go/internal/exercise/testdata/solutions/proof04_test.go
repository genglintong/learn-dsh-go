package proof

import (
	"context"
	"errors"
	"testing"

	"dsh-lesson/learn"
)

func TestProof04(t *testing.T) {
	calls := []learn.Call{{ID: "left", Name: "reserve"}, {ID: "right", Name: "reserve"}}
	effects := 0
	execute := func(learn.Call) string { effects++; return "ok" }
	model := learn.ModelFunc(func(_ context.Context, in []learn.Message) (learn.Message, error) {
		if len(in) == 1 {
			return learn.Message{Role: "assistant", Calls: calls}, nil
		}
		if len(in) != 4 || in[2].ReplyTo != "left" || in[3].ReplyTo != "right" {
			t.Fatal("第二次请求丢了结果的身份")
		}
		return learn.Message{Role: "assistant", Text: "OK"}, nil
	})
	if _, err := learn.Loop(t.Context(), model, execute, nil, "buy", 1); !errors.Is(err, learn.ErrBudget) || effects != 0 {
		t.Errorf("没有解释结果的轮次，执行了 %d 次", effects)
	}
	effects = 0
	if _, err := learn.Loop(t.Context(), model, execute, nil, "buy", 2); err != nil || effects != 2 {
		t.Fatal("有效的一批应执行两次", err)
	}
	effects = 0
	calls[1].ID = "left"
	if _, err := learn.Loop(t.Context(), model, execute, nil, "buy", 2); !errors.Is(err, learn.ErrReply) || effects != 0 {
		t.Errorf("重复 ID 未挡住整批，执行了 %d 次", effects)
	}
}
