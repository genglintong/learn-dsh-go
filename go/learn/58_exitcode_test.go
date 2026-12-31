package learn

import "testing"

func Test58InspectExit(t *testing.T) {
	for _, tc := range []struct {
		r    SearchEnd
		want string
	}{
		{SearchEnd{}, "parse"},
		{SearchEnd{Exit: 1}, "empty"},
		{SearchEnd{Exit: 1, Lost: true}, "SEARCH_RAW_OUTPUT_OVERFLOW"},
		{SearchEnd{Exit: 2, ErrText: "Regex parse error", Lost: true}, "SEARCH_INVALID_PATTERN"},
		{SearchEnd{Exit: 2, ErrText: "error parsing glob"}, "SEARCH_INVALID_PATTERN"},
		{SearchEnd{Exit: 2, ErrText: "no such file"}, "SEARCH_FAILED"},
		{SearchEnd{Exit: -1, Aborted: true}, "SEARCH_ABORTED"},
	} {
		got := InspectExit(tc.r)
		t.Logf("%+v → %s", tc.r, got)
		if got != tc.want {
			t.Errorf("want %s", tc.want)
		}
	}
}
