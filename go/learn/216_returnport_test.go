package learn

import (
	"testing"
)

func Test216Port(t *testing.T) {
	for raw, want := range map[string]int{"http://localhost:80": 80, "http://[::1]:9100/": 9100, "http://127.0.0.1:0031": 31, "http://localhost": 0, "http://localhost:0": 0, "http://shop.invalid:40": 0, "https://localhost:80": 0, "http://localhost:65536": 0} {
		if ReplyPort(raw) != want {
			t.Fatalf("端口应为 %d", want)
		}
	}
}
