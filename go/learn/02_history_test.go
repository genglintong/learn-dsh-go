package learn

import (
	"context"
	"errors"
	"testing"
)

func Test02History(t *testing.T) {
	history := make([]Message, 2, 4)
	history[0] = Message{Role: "user", Text: "单价 7"}
	history[1] = Message{Role: "assistant", Text: "记下了"}
	// An existing owner can see the spare capacity, even if len(history) stays 2.
	owner := history[:4]
	owner[2] = Message{Text: "keep"}
	model := ModelFunc(func(_ context.Context, in []Message) (Message, error) {
		if len(in) != 3 || in[0].Text != "单价 7" || in[2].Role != "user" || in[2].Text != "单价？" {
			return Message{}, errors.New("missing prior messages")
		}
		return Message{Role: "assistant", Text: "7"}, nil
	})
	got, err := Chat(t.Context(), model, history, "单价？")
	if err != nil || len(got) != 4 || got[3].Text != "7" {
		t.Fatalf("应传 3 条、返回 4 条，得到 %d 条，错误 %v", len(got), err)
	}
	if owner[2].Text != "keep" {
		t.Fatal("append 改写了调用方的底层数组，先复制切片")
	}
	failed, err := Chat(t.Context(), model, history, "别提交")
	if err == nil || len(failed) != 2 || owner[2].Text != "keep" {
		t.Fatal("失败必须保留原历史")
	}
	if rejected, err := Chat(t.Context(), model, history, "  "); !errors.Is(err, ErrBlank) || len(rejected) != len(history) {
		t.Fatal("空白输入不应触发调用或提交")
	}
	unexpected := ModelFunc(func(context.Context, []Message) (Message, error) {
		return Message{Role: "assistant", Calls: []Call{{ID: "A"}}}, nil
	})
	if rejected, err := Chat(t.Context(), unexpected, history, "单价？"); err == nil || len(rejected) != len(history) {
		t.Fatal("当前版本不接受需要调用工具的回答")
	}
	t.Log("旧历史 2 条 → 请求 3 条 → 成功后 4 条；失败仍是 2 条")
}
