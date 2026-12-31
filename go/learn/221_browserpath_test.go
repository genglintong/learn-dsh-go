package learn

import (
	"testing"
)

func Test221Page(t *testing.T) {
	home := "https://shop.invalid"
	alt := "https://other.invalid/dsh/authorize?ui=1"
	if PageTarget(home, alt, false) != "" || PageTarget(home, alt, true) != home+"/dsh/authorize?ui=1" {
		t.Fatal("只有显式重定向能换来源")
	}
	for _, u := range []string{home + "/dsh/error", home + "/dsh/authorize#page", "http://other.invalid/dsh/authorize", "https://reader@example.invalid/dsh/authorize"} {
		if PageTarget(home, u, true) != "" {
			t.Fatal("不能放宽路径和协议限制")
		}
	}
}
