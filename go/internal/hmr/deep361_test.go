package hmr

import (
	"context"
	"testing"
)

func TestDeep361Turn(t *testing.T) {
	var q Queue
	var turns []string
	err := q.RunExclusive(t.Context(), func(ctx context.Context) error {
		turns = append(turns, "one")
		if e := q.RunExclusive(ctx, func(context.Context) error { turns = append(turns, "nested"); return nil }); e != ErrNested {
			t.Fatal("必须拒绝重入")
		}
		return ErrDirectory
	})
	same(t, err, ErrDirectory)
	next := func(context.Context) error { turns = append(turns, "two"); return nil }
	must(t, q.RunExclusive(t.Context(), next))
	must(t, q.Close(t.Context()))
	same(t, q.RunExclusive(t.Context(), next), ErrClosed)
	same(t, turns, []string{"one", "two"})
}
