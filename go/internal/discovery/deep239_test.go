package discovery

import (
	"testing"
)

func TestDeep239Scope(t *testing.T) {
	first := Headers{"mode": "shop", "epoch": "a"}
	other := Headers{"epoch": "a", "mode": "shop"}
	target := "https://shop.invalid/models"
	scope := scopeOf(target, first)
	if scopeOf(target, other) != scope {
		t.Fatal("不能依赖遍历顺序")
	}
	other["epoch"] = "b"
	if scopeOf(target, other) == scope || scopeOf(target+"-other", first) == scope || scopeOf(target, Headers{"mode": "shop", "other": "a"}) == scope {
		t.Fatal("作用域缺少地址或认证信息")
	}
}
