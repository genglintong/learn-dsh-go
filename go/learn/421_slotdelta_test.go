package learn

import (
	"testing"
)

func Test421SlotDelta(t *testing.T) {
	create := SlotStep{Base: true, Create: true, Name: "fs", Config: "all"}
	read := SlotStep{Config: "read"}
	wrong := SlotStep{Name: "different", Config: "write"}
	reset := SlotStep{Base: true, Config: "default"}
	for _, tc := range []struct {
		list        []SlotStep
		first, last string
		changed     bool
	}{
		{[]SlotStep{create, read, wrong}, "all", "read", true},
		{[]SlotStep{read, create}, "all", "all", false},
		{[]SlotStep{create, read, reset}, "default", "default", false},
		{[]SlotStep{create, read, SlotStep{Config: "all"}}, "all", "all", false},
	} {
		b, a, d := SlotDelta(tc.list)
		if b != tc.first || a != tc.last || d != tc.changed {
			t.Fatalf("要核对两次组合的最终值。期待 %q、%q、%t，得到 %q、%q、%t", tc.first, tc.last, tc.changed, b, a, d)
		}
	}
}
