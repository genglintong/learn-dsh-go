package discovery

import (
	"testing"
)

func TestDeep238Restore(t *testing.T) {
	list := &Listing{Entries: []Entry{
		{ID: "deepseek-flash", Requirement: Requirement{Minimum: "8.0.0"}},
		{ID: "shop", Usable: true, Requirement: Requirement{Minimum: "0.1.0"}, Facts: Model{ID: "shop", InputModalities: []string{"text"}, MaxTokens: 400}},
	}}
	c := Resolve(list, Builtin(), nil, 300, Version)
	if len(c.Offered) != 1 || c.Offered[0].ID != "shop" || len(c.Resolution) != 3 || c.Find("shop").MaxTokens != 300 {
		t.Fatal("分别构造可选和可解析集合")
	}
	if c.Refusal("deepseek-flash") != Upgrade || c.Refusal("outside") != "" || c.Find("deepseek-v4-pro").ContextWindow == 0 {
		t.Fatal("遗漏和拒绝的含义不同")
	}
	c = Resolve(nil, Builtin(), nil, 300, Version)
	if len(c.Offered) != 2 || len(c.Refusals) != 0 {
		t.Fatal("脱机回退")
	}
}
