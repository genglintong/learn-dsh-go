package credentials

import (
	"testing"
)

func TestDeep208Target(t *testing.T) {
	for raw, want := range map[string]string{"https://SHOP.example.invalid:443/route?q=1": "https://shop.example.invalid", "https://shop.example.invalid:9443/": "https://shop.example.invalid:9443", "http://[::1]:80/a": "http://[::1]"} {
		if site, ok := originOf(raw); !ok || site != want {
			t.Fatal("只比较来源")
		}
	}
	for _, raw := range []string{"file:///", "https://name" + "@shop.example.invalid/", "/local", "https://"} {
		if _, ok := originOf(raw); ok {
			t.Fatal("无效来源")
		}
	}
}
