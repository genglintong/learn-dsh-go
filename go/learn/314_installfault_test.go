package learn

import (
	"testing"
)

func Test314Priority(t *testing.T) {
	for _, v := range []struct {
		timeout, missing bool
		log, want        string
	}{
		{true, true, "E404", "timeout"}, {false, true, "E404", "pnpm-missing"}, {false, false, "ENOTFOUND E404", "not-found"}, {false, false, "ENOTFOUND", "network"}, {false, false, "other", "unknown"}} {
		if PackageFault(v.timeout, v.missing, v.log) != v.want {
			t.Fatal("诊断优先级", v.want)
		}
	}
}
