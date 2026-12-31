package harness

import (
	"context"
	"strings"
)

type Code string

func (code Code) Error() string { return string(code) }

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type Event struct {
	Seq   int    `json:"seq"`
	Type  string `json:"type"`
	Round int    `json:"round,omitempty"`
}

type Result struct {
	Text   string  `json:"text"`
	Events []Event `json:"events"`
}

type Model interface {
	Complete(context.Context, []Message) (Message, error)
}

type Scripted struct{}

func (Scripted) Complete(_ context.Context, messages []Message) (Message, error) {
	return Message{Role: "assistant", Content: "echo: " + messages[len(messages)-1].Content}, nil
}

func Run(ctx context.Context, model Model, prompt string) (Result, error) {
	if strings.TrimSpace(prompt) == "" {
		return Result{}, Code("invalid_prompt")
	}
	events := []Event{{Seq: 1, Type: "turn.started"}, {Seq: 2, Type: "model.request", Round: 1}}
	answer, err := model.Complete(ctx, []Message{{Role: "user", Content: prompt}})
	if err != nil {
		return Result{}, err
	}
	events = append(events, Event{Seq: 3, Type: "turn.completed"})
	return Result{Text: answer.Content, Events: events}, nil
}
