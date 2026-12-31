package delivery

import (
	"net/url"
	"testing"
)

func TestDeep110Allowed(t *testing.T) {
	const endpoint = "https://shop.example:8443/v1/messages"
	if !Allowed(endpoint, "https://other.example, https://shop.example:8443") {
		t.Fatal("明确授权没有生效")
	}
	for _, v := range []string{"", "*", "https://shop.example", "https://shop.example:8443/", "http://shop.example:8443", "https://shop.example:8443?test", "https://shop.example:9443"} {
		if Allowed(endpoint, v) {
			t.Fatalf("不应接受来源 %q", v)
		}
	}
	withUser := url.URL{Scheme: "https", Host: "shop.example:8443", User: url.User("sample"), Path: "/v1"}
	if Allowed(withUser.String(), "https://shop.example:8443") {
		t.Fatal("不允许地址夹带身份")
	}
}
