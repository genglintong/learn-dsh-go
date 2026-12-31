package settings

import (
	"errors"
	"os"
	"testing"
)

func TestDeep287Lock(t *testing.T) {
	f := load(t)
	old := f.pick()
	ctx := t.Context()
	f.Config["score"] = 7
	check(t, os.WriteFile(f.ed.Path(), []byte(encoded([]Fields{{"id": ns, "config": f.Config}})), 0600))
	var conflict *Conflict
	if !errors.As(f.Update(ctx, ns, Fields{"score": 9}, &old.Revision), &conflict) || conflict.Actual != 1 {
		t.Fatal("必须先同步磁盘，识别旧表单")
	}
	eq(t, f.pick().Value["score"], 7)
	check(t, f.Update(ctx, ns, Fields{"score": 9}, rev(1)))
	eq(t, f.pick().Value["score"], 9)
}
