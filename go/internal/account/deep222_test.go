package account

import (
	"testing"
)

func TestDeep222Gate(t *testing.T) {
	good := "state=left&code=one"
	if code, status := callbackStatus("GET", good, "left", true); status != 0 || code != "one" {
		t.Fatal("接收一次")
	}
	if v, status := callbackStatus("GET", good, "left", false); status != 410 || v != "" {
		t.Fatal("已被领取的合法回调")
	}
	for _, q := range []string{good + "&code=two", good + "&state=left", "state=wrong&code=one", "state=left&code=", "state=left&code=%xx"} {
		if v, status := callbackStatus("GET", q, "left", false); v != "" || status != 400 {
			t.Fatal("先核对格式")
		}
	}
	if _, status := callbackStatus("POST", good, "left", true); status != 400 {
		t.Fatal("只接收 GET")
	}
}
