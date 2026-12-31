package discovery

import (
	"testing"
)

func TestDeep251Origin(t *testing.T) {
	base := "https://api.deepseek.com"
	if !FollowsPublicListing("https://API.DEEPSEEK.COM:443/proxy", Builtin()) {
		t.Fatal("默认端口和大小写不影响来源")
	}
	for _, bad := range []string{base + ".invalid", base + ":9443", "http://api.deepseek.com", "https://@api.deepseek.com", "/models"} {
		if FollowsPublicListing(bad, Builtin()) {
			t.Fatal("不应读取该来源")
		}
	}
	for _, edit := range []func([]Model){func(m []Model) { m[0].ImageTargetBytes++ }, func(m []Model) { m[0].ToolUpdate = "in-history" }, func(m []Model) { m[1].Description = "" }, func(m []Model) { m[0], m[1] = m[1], m[0] }} {
		values := Builtin()
		edit(values)
		if FollowsPublicListing(base, values) {
			t.Fatal("表已变化，不能跟随")
		}
	}
	if FollowsPublicListing(base, []Model{}) {
		t.Fatal("不能覆盖显式空表")
	}
}
