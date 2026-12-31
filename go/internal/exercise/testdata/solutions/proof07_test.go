package proof

import (
	"errors"
	"strings"
	"testing"

	"dsh-lesson/learn"
)

func TestProof07(t *testing.T) {
	const end = "data: [DONE]\n\n"
	frame := func(choice string) string { return `data: {"choices":[` + choice + `]}` + "\n\n" }
	partial := frame(`{"index":0,"delta":{"content":"half"}}`)
	cut := frame(`{"index":0,"delta":{},"finish_reason":"length"}`)
	for _, raw := range []string{partial, partial + cut + end} {
		if _, err := learn.DecodeSSE(strings.NewReader(raw)); !errors.Is(err, learn.ErrStream) {
			t.Error("不应接受截断结果")
		}
	}
	calls := frame(`{"index":0,"delta":{"tool_calls":[{"index":1,"id":"b"},{"index":0,"id":"a"}]}}`)
	out, err := learn.DecodeSSE(strings.NewReader(calls + end))
	if err != nil || len(out.Calls) != 2 || out.Calls[0].ID != "a" || out.Calls[1].ID != "b" {
		t.Error("顺序应为 a、b")
	}
}
