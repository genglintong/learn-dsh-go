package learn

import (
	"context"
	"errors"
	"io"

	"dsh-lesson/harness"
)

var ErrNotice = errors.New("unexpected settlement")

// Deliver reads a private, host-owned channel. Never use a model's text
// as a sender ID. The exercise uses one "child-<name>" per live parent.
func Deliver(ctx context.Context, started []harness.Activation, in <-chan harness.Settlement, handle func(harness.Settlement) error) error {
	waiting := make(map[string]bool, len(started))
	for _, a := range started {
		id := "child-" + a.Name
		if a.Kind != "activation" || a.Name == "" || waiting[id] {
			return ErrNotice
		}
		waiting[id] = true
	}
	for len(waiting) > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case notice, ok := <-in:
			if err := ctx.Err(); err != nil {
				return err
			}
			if !ok {
				return io.ErrUnexpectedEOF
			}
			s := notice.Source
			if s.Kind != "subagent-settled" || s.Form != "notice" || !waiting[s.SenderSessionID] ||
				(s.StopReason != "completed" && s.StopReason != "error") {
				return ErrNotice
			}
			if err := handle(notice); err != nil {
				return err
			}
			delete(waiting, s.SenderSessionID)
		}
	}
	return nil
}
