package settings

import (
	"testing"
)

func TestDeep284Resolve(t *testing.T) {
	f := load(t)
	v, ok, e := resolve(f.Schema, f.Config, true)
	check(t, e)
	if !ok || fields(v)["score"] != float64(4) {
		t.Fatal("缺省分数应为 4")
	}
	for _, patch := range []Fields{{"score": float64(21)}, {"score": "4"}, {"tray": []any{Fields{}}}} {
		if _, _, e := resolve(f.Schema, Merge(f.Config, patch), true); e == nil {
			t.Fatal("候选不合规")
		}
	}
}
