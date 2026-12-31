package learn

import (
	"errors"
	"testing"
)

func Test27OneMatch(t *testing.T) {
	for _, tc := range []struct {
		file, old, next string
		all             bool
		want            string
		problem         error
	}{
		{"q + 7", "q + 7", "q * 7", false, "q * 7", nil},
		{"old old", "old", "ok", false, "old old", ErrSeveralMatches},
		{"old old", "old", "$&", true, "$& $&", nil},
		{"aaa", "aa", "x", false, "xa", nil},
		{"q + 7", " + 7", "", false, "q", nil},
		{"one", "two", "three", true, "one", ErrMissingText},
		{"one", "", "three", true, "one", ErrMissingText},
	} {
		got, err := LiteralEdit(tc.file, tc.old, tc.next, tc.all)
		if !errors.Is(err, tc.problem) || got != tc.want {
			t.Fatalf("输入 %q，预期 %q, %v，实际 %q, %v", tc.file, tc.want, tc.problem, got, err)
		}
	}
}
