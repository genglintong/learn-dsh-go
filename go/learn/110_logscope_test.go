package learn

import (
	"testing"
)

func Test110AllowLog(t *testing.T) {
	url := "https://shop.example:8443/v1/messages"
	for _, wrong := range []string{"*", "http://shop.example:8443", "https://shop.example", "https://shop.example:8443/v1", "https://shop.example:8443.other"} {
		if AllowLog(url, []string{wrong}) {
			t.Fatalf("意外放行 %q", wrong)
		}
	}
	if AllowLog(url, nil) || !AllowLog(url, []string{"https://other.example", "https://SHOP.example:8443"}) {
		t.Fatal("只匹配宿主明确列出的源")
	}
}
