package preset

import (
	"testing"
)

func TestDeep294Resolve(t *testing.T) {
	r, f := shop(t)
	add(t, r, f.Base)
	add(t, r, f.Alt)
	r.SetDefault("gift")
	v, e := r.Resolve("")
	assertOK(t, e)
	same(t, v.ID, "gift")
	v, e = r.Resolve("store")
	assertOK(t, e)
	same(t, v.ID, "store")
	_, e = r.Resolve("gone")
	same(t, e, ErrNotFound)
	empty := New(Defaults{}, nil)
	defer empty.Close()
	_, e = empty.Resolve("")
	same(t, e, ErrNoDefault)
}
