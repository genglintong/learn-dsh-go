package learn

import (
	"testing"
)

func Test289Reply(t *testing.T) {
	for _, x := range []struct {
		ns                 string
		clash, bad, active bool
		want               string
	}{
		{"", false, false, true, "gateway/bad-request"}, {"probe", true, true, true, "settings/conflict"}, {"probe", false, true, true, "settings/rejected"}, {"probe", false, false, false, "gateway/internal"}, {"probe", false, false, true, "已保存"},
	} {
		if got := FormReply(x.ns, x.clash, x.bad, x.active); got != x.want {
			t.Fatal(x.want, got)
		}
	}
}
