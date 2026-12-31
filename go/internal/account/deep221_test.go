package account

import (
	"testing"
)

func TestDeep221Page(t *testing.T) {
	home := "https://shop.invalid"
	path := "/dsh/authorize"
	raw := "https://elsewhere.invalid" + path + "?ui=1"
	if _, e := browserURL(raw, home, path, false); e == nil {
		t.Fatal("未开启重写")
	}
	got, e := browserURL(raw, home, path, true)
	if e != nil || got != home+path+"?ui=1" {
		t.Fatal("保留查询，只向所选平台发请求")
	}
	for _, v := range []string{home + path + "#page", home + "/dsh/authorized", "http://elsewhere.invalid" + path, "https://reader@example.invalid" + path} {
		if _, e := browserURL(v, home, path, true); e == nil {
			t.Fatal("重写开关不能放弃其他限制")
		}
	}
}
