package learn

import (
	"errors"
	"strings"
	"testing"
)

func Test417FinishPluginRun(t *testing.T) {
	for _, tc := range []struct {
		child            int
		failures, events string
		code             int
		result           string
	}{
		{23, "", "", 23, "child"}, {127, "", "", 127, "child"},
		{0, "v", "vr", 1, "restored"}, {0, "vr", "vr", 1, "repair-failed"},
		{0, "a", "va", 1, "installed-only"}, {0, "", "va", 0, "accepted"},
	} {
		var events string
		step := func(label string) func() error {
			return func() error {
				events += label
				if strings.Contains(tc.failures, label) {
					return errors.New("refused")
				}
				return nil
			}
		}
		code, result := FinishPluginRun(tc.child, step("v"), step("r"), step("a"))
		if code != tc.code || result != tc.result || events != tc.events {
			t.Errorf("子进程 %d，故障 %q，执行顺序 %q，返回 %d/%s", tc.child, tc.failures, events, code, result)
		}
	}
}
