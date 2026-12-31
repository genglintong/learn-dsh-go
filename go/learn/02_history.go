package learn

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
)

type Call struct {
	ID   string
	Name string
	Args json.RawMessage
}

type Message struct {
	Role    string
	Text    string
	Calls   []Call
	ReplyTo string
}

// The model borrows a read-only history for the duration of one request.
type Model interface {
	Complete(context.Context, []Message) (Message, error)
}
type ModelFunc func(context.Context, []Message) (Message, error)

func (fn ModelFunc) Complete(ctx context.Context, in []Message) (Message, error) { return fn(ctx, in) }

func Chat(ctx context.Context, model Model, history []Message, prompt string) ([]Message, error) {
	if err := checkPrompt(ctx, prompt); err != nil {
		return history, err
	}
	pending := append(slices.Clone(history), Message{Role: "user", Text: prompt})
	reply, err := model.Complete(ctx, pending)
	if err != nil {
		return history, err
	}
	if reply.Role != "assistant" || len(reply.Calls) > 0 {
		return history, errors.New("expected text reply")
	}
	return append(pending, reply), nil
}
