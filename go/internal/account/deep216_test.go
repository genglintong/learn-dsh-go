package account

import (
	"testing"
)

func TestDeep216Return(t *testing.T) {
	v, e := loginOrigin("http://LOCALHOST:00080/")
	if e != nil || v != "http://localhost:80" {
		t.Fatal("默认端口在回调来源中也必须显式保留")
	}
	for _, raw := range []string{"https://localhost:1", "http://127.0.0.1", "http://[::1]:0", "http://127.0.0.1:65536", "http://localhost:2/a", "http://other.invalid:5001", "http://localhost:1?ok"} {
		if _, e := loginOrigin(raw); e == nil {
			t.Fatal("不允许的回调来源")
		}
	}
}
