package learn

import (
	"testing"
)

func Test215Service(t *testing.T) {
	if !HostService("https://shop.invalid/", false) || !HostService("http://127.0.0.1:4010", true) {
		t.Fatal("允许的来源")
	}
	if HostService("http://localhost", false) {
		t.Fatal("回环 HTTP 要显式启用")
	}
	for _, s := range []string{"https://shop.invalid/x", "https://shop.invalid?q=1", "http://shop.invalid", "https://name@example.invalid", "http://localhost.invalid", "file:///x"} {
		if HostService(s, true) {
			t.Fatal("错误来源也能接收请求")
		}
	}
}
