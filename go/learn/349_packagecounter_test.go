package learn

import (
	"testing"
)

func Test349Outcome(t *testing.T) {
	for _, q := range []struct {
		ok, on, hot bool
		want        string
	}{{false, true, true, "恢复清单"}, {true, false, true, "已安装未选中"}, {true, true, false, "已选中待重启"}, {true, true, true, "已选中待核实"}} {
		if InstallOutcome(q.ok, q.on, q.hot) != q.want {
			t.Fatal(q.want)
		}
	}
}
