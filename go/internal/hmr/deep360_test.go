package hmr

import (
	"context"
	"testing"
)

func TestDeep360InitialAndClose(t *testing.T) {
	_, p, _ := source(t)
	write(t, p, "v1", 3000)
	calls := make(chan bool, 2)
	set := watcher(t)
	refresh := func(context.Context) error { calls <- true; return nil }
	w, e := set.Watch(t.Context(), p, refresh)
	must(t, e)
	defer w.Close(context.Background())
	if cap(w.dirty) != 1 {
		t.Fatal("只能预留一次补跑")
	}
	if _, e = set.Watch(t.Context(), p, refresh); e != ErrRegistered {
		t.Fatal("重复订阅")
	}
	receive(t, calls)
	must(t, w.Close(t.Context()))
	again, e := set.Watch(t.Context(), p, refresh)
	must(t, e)
	defer again.Close(context.Background())
	receive(t, calls)
}
