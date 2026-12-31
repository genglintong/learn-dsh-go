package discovery

import (
	"testing"
)

func TestDeep231Listing(t *testing.T) {
	for base, want := range map[string]string{"https://shop.invalid/anthropic/v1": "https://shop.invalid/models", "http://[::1]:8888/path": "http://[::1]:8888/models", "https://shop.invalid?store=1": "https://shop.invalid/models"} {
		if u, e := ModelListingURL(base); e != nil || u != want {
			t.Fatal("必须回到当前来源的根目录")
		}
	}
	for _, base := range []string{"ftp://shop.invalid", "/models", "https://guest@example.invalid", "http://:8000"} {
		if _, e := ModelListingURL(base); e == nil {
			t.Fatal("不应接受有歧义的地址")
		}
	}
}
