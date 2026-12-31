package learn

import (
	"errors"
	"testing"
)

func Test409ApprovalAction(t *testing.T) {
	for _, tc := range []struct {
		action, target    string
		risk, exact, fail bool
		calls             int
		response          string
	}{
		{"allow-version", "2.0.0", true, true, false, 1, "allowed"},
		{"allow-version", "2.0.0", false, true, false, 0, ""},
		{"allow-version", "1.0.0", true, true, false, 0, ""},
		{"allow-version", "2.0.0", true, false, false, 0, ""},
		{"allow-version", "2.0.0", true, true, true, 1, ""},
		{"revoke-version", "1.0.0", false, true, false, 1, "revoked"},
		{"revoke-version", "2.0.0", true, true, false, 0, ""},
	} {
		calls := 0
		save := func(allow bool) error {
			calls++
			if allow != (tc.action == "allow-version") {
				t.Error("写入方向反了")
			}
			if tc.fail {
				return errors.New("read only")
			}
			return nil
		}
		word, ok := ApprovalAction(tc.action, VersionArgs{"stock@1.0.0", tc.target, tc.risk}, "2.0.0", tc.exact, save)
		if ok != (tc.response != "") || word != tc.response || calls != tc.calls {
			t.Errorf("%s 目标 %s，写入 %d 次，收到 %q", tc.action, tc.target, calls, word)
		}
	}
}
