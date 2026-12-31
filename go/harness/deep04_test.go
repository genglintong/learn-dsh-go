package harness

import (
	"context"
	"errors"
	"testing"
)

type fixedBatch []ToolCall

func (m fixedBatch) Complete(_ context.Context, history []Message, _ []ToolDefinition) (Message, error) {
	if len(history) == 1 {
		return Message{Role: "assistant", ToolCalls: m}, nil
	}
	return Message{Role: "assistant", Content: "ok"}, nil
}

// The first valid operation would have an effect. Reject the entire malformed
// batch before entering any tool, even when only the last call is malformed.
func TestDeep04BeforeEffects(t *testing.T) {
	runs := 0
	reg, err := NewSDKRegistry("", Tool{
		Definition: definition("reserve", "Reserve a seat", nil),
		Run:        func(map[string]any) (string, bool) { runs++; return "ok", true },
	})
	if err != nil {
		t.Fatal(err)
	}
	a, b := toolCall("a", "reserve", "{}"), toolCall("b", "reserve", "{}")
	for _, tc := range []struct {
		name string
		bad  ToolCall
	}{
		{"重复 ID", a}, {"空 ID", toolCall("", "reserve", "{}")}, {"空名称", toolCall("b", "", "{}")},
		{"调用类型", ToolCall{ID: "b", Type: "other", Function: b.Function}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runs = 0
			_, err := Run(t.Context(), fixedBatch{a, tc.bad}, reg, nil, "reserve twice", 2)
			if !errors.Is(err, Code("invalid_model_response")) || runs != 0 {
				t.Fatalf("整批拒绝应发生在第一次执行前，已执行 %d 次，错误 %v", runs, err)
			}
		})
	}
	runs = 0
	for i := 0; i < 2; i++ {
		if _, err = Run(t.Context(), fixedBatch{a, b}, reg, nil, "reserve twice", 2); err != nil {
			t.Fatal("ID 只在本批内唯一", err)
		}
	}
	if runs != 4 {
		t.Fatalf("两批共应执行四次，实际 %d", runs)
	}
}
