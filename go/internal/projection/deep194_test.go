package projection

import (
	"testing"
)

func TestDeep194Life(t *testing.T) {
	v := lesson(t)
	h, id := v.Header, v.Record.Identity
	id.Seeded = true
	h.Seeded = true
	id.Inherited = 7
	id.Version--
	if !id.sameLife(h) {
		t.Fatal("列表尚未获得确切切点")
	}
	other := h
	other.Created++
	moved := h
	moved.CWD = "/other"
	if id.sameLife(other) || id.sameLife(moved) || id.sameLife(v.Header) {
		t.Fatal("创建时间、起点或继承标志不同")
	}
}
