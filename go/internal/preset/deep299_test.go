package preset

import (
	"testing"
)

func TestDeep299Parent(t *testing.T) {
	r, f := shop(t)
	release := add(t, r, f.Base)
	parent := mount(t, r, "store")
	release()
	add(t, r, f.Renew)
	child, err := parent.ComposeFrom()
	assertOK(t, err)
	defer child.Close()
	parent.Close()
	assertTools(t, child, "stock")
	assertTools(t, mount(t, r, "store"), "price")
	_, err = parent.ComposeFrom()
	same(t, err, ErrNotFound)
}
