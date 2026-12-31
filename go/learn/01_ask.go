// Package learn builds a small Agent in stages. The first seven use only Go's
// standard library. Starting at 08 we work with the repository's real harness.
package learn

import (
	"context"
	"errors"
	"strings"
)

type Complete func(context.Context, string) (string, error)

var ErrBlank = errors.New("empty prompt")

func checkPrompt(ctx context.Context, prompt string) error {
	if strings.TrimSpace(prompt) == "" {
		return ErrBlank
	}
	return ctx.Err()
}

func Ask(ctx context.Context, model Complete, prompt string) (string, error) {
	if err := checkPrompt(ctx, prompt); err != nil {
		return "", err
	}
	return model(ctx, prompt)
}
