package learn

import (
	"context"

	"dsh-lesson/harness"
)

// Admit returns after handing off a bounded task. It must not wait for
// inference. An error means no activation was published.
type Admit func(context.Context, string, string) error

func StartChild(ctx context.Context, names *harness.ChildNames, requested *string, prompt string, admit Admit) (harness.Activation, error) {
	var empty harness.Activation
	if err := checkPrompt(ctx, prompt); err != nil {
		return empty, err
	}
	name, finish, code := names.Reserve(requested)
	if code != "" {
		return empty, code
	}
	defer finish(false)
	if err := admit(ctx, name, prompt); err != nil {
		return empty, err
	}
	finish(true)
	return harness.Activation{Kind: "activation", Name: name}, nil
}
