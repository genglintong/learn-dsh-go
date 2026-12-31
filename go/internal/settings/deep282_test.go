package settings

import (
	"testing"
)

func TestDeep282Reset(t *testing.T) {
	f := load(t)
	base := fields(Project(Form(f.Schema), f.Config))
	current := base
	for _, op := range append(f.Paths, f.Removed...) {
		next, e := ApplyPathOp(f.Schema, current, base, op)
		check(t, e)
		current = next
	}
	eq(t, current, Fields{"page": Fields{"accent": "blue"}, "tags": Fields{"a": "a"}, "tray": []Fields{{"name": "cup"}}})
	if _, e := ApplyPathOp(f.Schema, current, base, Op{Op: "unset", Path: []string{"page", "host"}}); e == nil {
		t.Fatal("不能取消普通字段")
	}
}
