package learn

import (
	"testing"
)

func Test325Redundant(t *testing.T) {
	for _, r := range []struct {
		base, exists, only, now, want bool
		verb                          string
	}{
		{true, true, true, false, true, "删开关"}, {true, true, false, false, true, "改字段"}, {true, false, false, true, false, "添覆盖"}, {false, true, true, true, true, "保持"}, {true, true, true, true, true, "删开关"}} {
		if SwitchAction(r.base, r.exists, r.only, r.now, r.want) != r.verb {
			t.Fatal("要先试算删掉开关会发生什么", r.verb)
		}
	}
}
