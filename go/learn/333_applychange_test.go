package learn

import (
	"testing"
)

func Test333TwoFacts(t *testing.T) {
	for _, x := range []struct {
		after                string
		hot, failed, changed bool
		result               string
	}{
		{"a", false, false, false, "需要重启"}, {"b", true, true, true, "失败"}, {"b", true, false, true, "已生效"}} {
		c, r := ApplyReceipt("a", x.after, x.hot, x.failed)
		if c != x.changed || r != x.result {
			t.Fatal("磁盘与应用结果是两条独立证据")
		}
	}
}
