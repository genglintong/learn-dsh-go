package learn

import (
	"testing"
)

func Test87WhoStopped(t *testing.T) {
	for _, v := range []struct {
		on       bool
		ms, stop int
		code     string
		at       int
	}{
		{true, 25, -1, "TOOL_TIMEOUT", 32}, {true, 25, 15, "ABORTED", 22}, {false, 25, -1, "OK", 80},
		{true, 100, -1, "OK", 80}, {true, 0, 60, "ABORTED", 67}, {true, 25, 27, "TOOL_TIMEOUT", 32},
	} {
		code, at := DeadlineResult(v.on, v.ms, 80, v.stop, 7)
		if code != v.code || at != v.at {
			t.Errorf("策略 %t，预算 %d，撤销 %d，期望 %s 在 %d 交付，得到 %s 和 %d", v.on, v.ms, v.stop, v.code, v.at, code, at)
		}
	}
}
