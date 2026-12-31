package preset

import (
	"testing"
)

func TestDeep298Collect(t *testing.T) {
	r, f := shop(t)
	remove := add(t, r, f.Base)
	l, e := r.Acquire("store")
	assertOK(t, e)
	defer l.Close()
	g := l.generation
	calls := 0
	g.close = append(g.close, func() { calls++ })
	remove()
	same(t, calls, 0)
	same(t, len(r.generations), 1)
	l.Close()
	l.Close()
	same(t, calls, 1)
	same(t, len(r.generations), 0)
	if r.collect(g) != nil {
		t.Fatal("不能再次取出清理函数")
	}
}
