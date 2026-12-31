package settings

import (
	"testing"
)

func TestDeep285Policy(t *testing.T) {
	f := load(t)
	undo, e := f.Configure(ns, false)
	check(t, e)
	eq(t, f.pick().AutoGenerate, false)
	if _, e = f.Configure(ns, true); e == nil {
		t.Fatal("所有者已存在")
	}
	undo()
	undoNext, e := f.Configure(ns, false)
	check(t, e)
	undo()
	eq(t, f.pick().AutoGenerate, false)
	undoNext()
	eq(t, f.pick().AutoGenerate, true)
	eq(t, f.pick().Revision, 0)
}
