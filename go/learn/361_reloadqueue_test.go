package learn

import (
	"slices"
	"testing"
)

func Test361Turns(t *testing.T) {
	for _, c := range []struct{ ops, want []string }{
		{[]string{"save", "fail", "retry"}, []string{"save", "fail", "retry"}},
		{[]string{"a", "nested", "canceled", "b"}, []string{"a", "b"}},
		{[]string{"first", "close", "last"}, []string{"first"}}, {nil, nil},
	} {
		if got := ReloadTurns(c.ops); !slices.Equal(got, c.want) {
			t.Error(c.ops, got)
		}
	}
}
