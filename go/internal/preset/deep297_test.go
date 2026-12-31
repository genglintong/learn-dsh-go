package preset

import (
	"testing"
)

func TestDeep297Acquire(t *testing.T) {
	r, f := shop(t)
	add(t, r, f.Base)
	add(t, r, f.Broken)
	a, err := r.Acquire("")
	assertOK(t, err)
	defer a.Close()
	b, err := r.Acquire("store")
	assertOK(t, err)
	defer b.Close()
	same(t, a.Key(), b.Key())
	same(t, a.generation.refs, 2)
	a.Close()
	a.Close()
	same(t, b.generation.refs, 1)
	_, err = r.Acquire(f.Broken.ID)
	same(t, err, ErrInvalid)
	_, err = r.Acquire("missing")
	same(t, err, ErrNotFound)
}
