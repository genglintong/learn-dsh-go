package learn

import (
	"testing"
)

func Test99Next(t *testing.T) {
	root := "https://shop.example:8443/list/pens"
	for _, tt := range []struct {
		to   string
		left int
		want string
	}{
		{"../price", 2, "https://shop.example:8443/price"},
		{"//other.example/price", 2, "!foreign"},
		{"http://shop.example:8443/price", 2, "!foreign"},
		{"https://shop.example/price", 2, "!foreign"},
		{"http://name@example.org/", 2, "!invalid"}, {"/price", 0, "!stop"}, {"", 1, "!stop"},
	} {
		if got := NextWebPage(root, tt.to, tt.left); got != tt.want {
			t.Errorf("目标 %q 剩 %d 跳，得到 %q，想要 %q", tt.to, tt.left, got, tt.want)
		}
	}
}
