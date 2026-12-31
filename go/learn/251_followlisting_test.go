package learn

import (
	"testing"
)

func Test251Follow(t *testing.T) {
	base := []string{"flash", "pro"}
	if !FollowCatalog("https://API.DEEPSEEK.COM:443/path", []string{"flash", "pro"}, base) {
		t.Fatal("没有规范化默认来源")
	}
	for _, bad := range []string{"https://api.deepseek.com.invalid", "https://api.deepseek.com:8443", "http://api.deepseek.com", "https://@api.deepseek.com", "/proxy"} {
		if FollowCatalog(bad, base, base) {
			t.Fatal("来源不符")
		}
	}
	if FollowCatalog("https://api.deepseek.com", []string{"pro", "flash"}, base) {
		t.Fatal("顺序已变")
	}
}
