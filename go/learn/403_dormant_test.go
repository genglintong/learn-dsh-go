package learn

import "testing"

func Test403NeedsConfig(t *testing.T) {
	for _, tc := range []struct{ required, group, disabled, expression, want bool }{
		{true, false, false, false, true}, {true, false, true, false, false},
		{true, false, false, true, false}, {false, true, true, false, true},
		{false, true, false, true, true}, {false, false, false, false, false},
	} {
		if got := NeedsConfig(tc.required, tc.group, tc.disabled, tc.expression); got != tc.want {
			t.Errorf("组合 %+v 得到 %t，先考虑 group", tc, got)
		}
	}
}
