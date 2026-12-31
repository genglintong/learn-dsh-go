package learn

import (
	"testing"
)

func Test418LaunchTarget(t *testing.T) {
	for _, tc := range []struct {
		list []string
		want string
	}{
		{[]string{"base", "stock", "headless"}, "headless"},
		{[]string{"stock", "sdk-minimal", "sale"}, "sdk-minimal"},
		{[]string{"base", "headless", "web-app"}, ""},
		{[]string{"headless", "base"}, ""},
		{[]string{"sdk-minimal", "sdk-minimal"}, ""},
		{[]string{"stock"}, ""},
	} {
		if got := LaunchTarget(tc.list); got != tc.want {
			t.Fatalf("清单 %v 应识别为 %q，得到 %q。检查内置层的相对次序", tc.list, tc.want, got)
		}
	}
}
