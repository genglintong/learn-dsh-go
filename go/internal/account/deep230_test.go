package account

import (
	"context"
	"net/http"
	"testing"
)

func TestDeep230Session(t *testing.T) {
	epoch, end := context.WithCancel(t.Context())
	defer end()
	host := "https://shop.invalid"
	p := &PlatformSession{origin: host, token: randomString(), epoch: epoch, headers: http.Header{"X-Mode": {"shop"}}}
	for _, x := range []struct{ url, override string }{{"https://outside.invalid/", ""}, {host + "/", "outside.invalid"}} {
		r, _ := http.NewRequest("GET", x.url, nil)
		r.Host = x.override
		if p.Apply(r) == nil || r.Header.Get(Header) != "" {
			t.Fatal("不匹配的目标")
		}
	}
	req, _ := http.NewRequest("GET", host+"/usage", nil)
	if p.Apply(req) != nil || req.Header.Get(Header) == "" || req.Header.Get("X-Mode") != "shop" {
		t.Fatal("同源目标")
	}
	end()
	later, _ := http.NewRequest("GET", host+"/usage", nil)
	if p.Apply(later) == nil || later.Header.Get(Header) != "" {
		t.Fatal("过期后拒绝")
	}
}
