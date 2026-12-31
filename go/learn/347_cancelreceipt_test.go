package learn

import (
	"testing"
)

func Test347Cancel(t *testing.T) {
	for _, q := range []struct {
		p, a, s bool
		want    string
	}{{false, false, false, "没有运行"}, {true, true, false, "为时已晚"}, {true, false, false, "等待清理"}, {true, false, true, "已取消"}} {
		if StopInstall(q.p, q.a, q.s) != q.want {
			t.Fatal(q.want)
		}
	}
}
