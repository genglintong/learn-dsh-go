package learn

import (
	"context"
	"errors"
)

var ErrParentStop = errors.New("aborted by parent")

// LiveTurns is owned by the root event loop. Its functions belong to turns,
// not to whole sessions. Only resolved IDs reach this boundary.
type LiveTurns struct {
	Root   string
	Cancel map[string]context.CancelCauseFunc
}

func (t LiveTurns) Interrupt(caller, target string) error {
	if caller == target {
		return ErrNoAuthority
	}
	stop := t.Cancel[target]
	if stop == nil {
		return nil
	}
	if caller != t.Root {
		return ErrNoAuthority
	}
	stop(ErrParentStop)
	return nil
}
