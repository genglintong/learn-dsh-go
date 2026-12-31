package learn

import (
	"errors"
	"strings"
)

var (
	ErrMissingText    = errors.New("old text not found")
	ErrSeveralMatches = errors.New("multiple matches")
)

// LiteralEdit operates on LF-normalized input. On failure it returns the
// unchanged text so callers can inspect the proposal without touching disk.
func LiteralEdit(before, old, next string, all bool) (string, error) {
	if old == "" {
		return before, ErrMissingText
	}
	matches := strings.Count(before, old)
	if matches == 0 {
		return before, ErrMissingText
	}
	if matches > 1 && !all {
		return before, ErrSeveralMatches
	}
	return strings.ReplaceAll(before, old, next), nil
}
