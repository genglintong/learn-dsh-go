package learn

import (
	"testing"
)

func Test341Guard(t *testing.T) {
	for _, q := range []struct {
		found, valid, alive bool
		want                string
	}{{false, false, false, "直接开始"}, {true, false, false, "人工核实"}, {true, true, true, "等待退出"}, {true, true, false, "清除旧记录"}} {
		if GuardRun(q.found, q.valid, q.alive) != q.want {
			t.Fatal(q.want)
		}
	}
}
