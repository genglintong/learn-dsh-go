package learn

import (
	"testing"
)

func Test423FoldSwitch(t *testing.T) {
	yes, no, read, write := true, false, "read", "write"
	items := []FileSwitch{{&yes, &read}, {nil, &write}, {&no, nil}}
	for i, want := range []struct {
		cfg string
		off bool
	}{{"read", true}, {"write", true}, {"write", false}} {
		c, d := FoldSwitch(items[:i+1])
		if c != want.cfg || d != want.off {
			t.Fatalf("第 %d 层之后应是 %s、disabled=%t，得到 %s、%t", i+1, want.cfg, want.off, c, d)
		}
	}
}
