package learn

import (
	"testing"
)

func Test218Reply(t *testing.T) {
	for _, r := range []struct {
		http, outer, biz int
		signed           bool
		want             string
	}{
		{200, 0, 0, true, "ok"}, {200, 0, 1, false, "protocol"}, {200, 40003, 0, true, "expired"}, {200, 40003, 0, false, "protocol"},
		{401, 0, 0, true, "expired"}, {401, 0, 0, false, "network"}, {500, 40003, 0, true, "network"}} {
		if PlatformReply(r.http, r.outer, r.biz, r.signed) != r.want {
			t.Fatal("先按响应层判断，再核对这次有没有携带授权", r.want)
		}
	}
}
