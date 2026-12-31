package account

import (
	"testing"
)

func TestDeep215Service(t *testing.T) {
	for raw, want := range map[string]string{"https://Shop.invalid:443/": "https://shop.invalid", "http://127.0.0.1:4010": "http://127.0.0.1:4010", "http://[::1]/": "http://[::1]"} {
		if got, e := platformOrigin(raw, true); e != nil || got != want {
			t.Fatal("规范化来源")
		}
	}
	for _, raw := range []string{"http://outside.invalid", "https://shop.invalid/path", "https://shop.invalid/?test=1", "https://name@example.invalid", "https://shop.invalid/#top", "https://shop.invalid:77777"} {
		if _, e := platformOrigin(raw, true); e == nil {
			t.Fatal("拒绝无效来源")
		}
	}
	if _, e := platformOrigin("http://localhost:4001", false); e == nil {
		t.Fatal("未经允许的回环 HTTP")
	}
}
