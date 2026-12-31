package harness

import (
	"context"
	"errors"
	"slices"
	"testing"
)

type reviewPrefixModel struct{}

func (reviewPrefixModel) Complete(context.Context, []Message, []ToolDefinition) (Message, error) {
	a := Message{Role: "assistant"}
	for _, id := range []string{"a", "b"} {
		a.ToolCalls = append(a.ToolCalls, ToolCall{ID: id, Type: "function", Function: ToolFunction{Name: "catalog_status", Arguments: "{}"}})
	}
	return a, nil
}

func TestReviewCommittedPrefix(t *testing.T) {
	registry, err := NewRegistry("")
	if err != nil {
		t.Fatal(err)
	}
	app := App{Model: reviewPrefixModel{}, Registry: registry, Rounds: 2}
	disk := errors.New("write failed")
	var log []string
	_, err = app.RunSDKObserved(t.Context(), "check", "fixture", SDKTurn{
		Observe: func(e Event, _ int) error {
			if e.Type != "tool.result" {
				return nil
			}
			if e.CallID == "b" {
				return disk
			}
			log = append(log, e.CallID)
			return nil
		},
		AfterTool: func(_ context.Context, c ToolCall, _ string) (SDKToolReview, error) {
			return SDKToolReview{Context: []string{"hint " + c.ID}}, nil
		},
		ToolContext: func(hints []string) error { log = append(log, hints...); return nil },
	})
	if !errors.Is(err, disk) || !slices.Equal(log, []string{"a", "hint a"}) {
		t.Fatalf("记录 %v，错误 %v", log, err)
	}
}
