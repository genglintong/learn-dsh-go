package web

import (
	"strings"
	"testing"
)

func TestDeep99Redirect(t *testing.T) {
	base, _ := parseURL("https://shop.example/catalog/list")
	for _, tt := range []struct{ to, want, code string }{
		{"../price", "https://shop.example/price", ""},
		{"https://SHOP.example:443/next", "https://shop.example/next", ""},
		{"//other.example/next", "", "WEB_REDIRECT_BLOCKED"},
		{"http://shop.example/next", "", "WEB_REDIRECT_BLOCKED"},
		{"//shop.example:8443/a", "", "WEB_REDIRECT_BLOCKED"},
		{"file:///x", "", "WEB_INVALID_URL"},
		{"//name@example.org/a", "", "WEB_BLOCKED_URL"},
		{"/" + strings.Repeat("p", 2048), "", "WEB_INVALID_URL"},
	} {
		got, e := redirect(base, tt.to)
		dest, code := "", ""
		if got != nil {
			dest = got.String()
		}
		if e != nil {
			code = e.Code
		}
		if dest != tt.want || code != tt.code {
			t.Errorf("希望 %q %q，得到 %q %q", tt.want, tt.code, dest, code)
		}
	}
}
