package learn

import (
	"context"
	"errors"
	"slices"
)

var (
	ErrBudget = errors.New("round limit")
	ErrReply  = errors.New("invalid assistant reply")
)

func Loop(ctx context.Context, model Model, execute Execute, history []Message, prompt string, limit int) ([]Message, error) {
	if err := checkPrompt(ctx, prompt); err != nil {
		return history, err
	}
	messages := append(slices.Clone(history), Message{Role: "user", Text: prompt})
	for round := 1; round <= limit; round++ {
		if err := ctx.Err(); err != nil {
			return history, err
		}
		reply, err := model.Complete(ctx, messages)
		if err != nil {
			return history, err
		}
		if reply.Role != "assistant" {
			return history, ErrReply
		}
		messages = append(messages, reply)
		if len(reply.Calls) == 0 {
			return messages, nil
		}
		// Preserve one request for the model to interpret the results.
		if round == limit {
			return history, ErrBudget
		}
		seen := make(map[string]bool)
		for _, c := range reply.Calls {
			if c.ID == "" || c.Name == "" || seen[c.ID] {
				return history, ErrReply
			}
			seen[c.ID] = true
		}
		for _, c := range reply.Calls {
			if err := ctx.Err(); err != nil {
				return history, err
			}
			messages = append(messages, Message{Role: "tool", ReplyTo: c.ID, Text: execute(c)})
		}
	}
	return history, ErrBudget
}
