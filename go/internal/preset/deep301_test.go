package preset

import (
	"io"
	"testing"
)

func TestDeep301Transfer(t *testing.T) {
	r, f := shop(t)
	add(t, r, f.Base)
	add(t, r, f.Alt)
	b := mount(t, r, "store")
	count := 0
	save := func(string) error { count++; return nil }
	err := b.Select("gift", nil, func(string) error { return io.ErrShortWrite })
	same(t, err, io.ErrShortWrite)
	assertTools(t, b, "stock")
	assertOK(t, b.Select("gift", nil, save))
	assertOK(t, b.Select("gift", nil, save))
	same(t, count, 1)
	assertTools(t, b, "toy")
	same(t, b.Select("gift", func() bool { return true }, save), ErrLocked)
}
