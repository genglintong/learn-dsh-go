package delivery

import "testing"

func TestDeep113List(t *testing.T) {
	const endpoint = "https://shop.example"
	c := Default(endpoint, "")
	if c.List(endpoint) != nil {
		t.Fatal("授权日志不能代替授权清单")
	}
	c.PackageOrigins = endpoint
	c.Add("copy", group+"session")
	c.Disable("session-title", true)
	got := c.List(endpoint)
	if got == nil || got.Version != 1 || len(got.Packages) < 2 {
		t.Fatal("缺清单")
	}
	count := 0
	for i, p := range got.Packages {
		if p.Name == group+"session" {
			count++
		}
		if p.Name == group+"session-title" || i > 0 && got.Packages[i-1].Name >= p.Name {
			t.Fatal("禁用、去重或排序失败")
		}
	}
	if count != 1 {
		t.Fatal("同一模块只出现一次")
	}
	c.Disable(PackagePlugin, true)
	if c.List(endpoint) != nil {
		t.Fatal("禁用后不能再附带清单")
	}
}
