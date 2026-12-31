package learn

import (
	"testing"
)

func Test222Callback(t *testing.T) {
	if CallbackDecision("GET", 1, 1, true, true) != 0 || CallbackDecision("GET", 1, 1, true, false) != 410 {
		t.Fatal("有效回调只能领取一次")
	}
	for _, v := range []int{CallbackDecision("GET", 2, 1, true, false), CallbackDecision("GET", 1, 2, true, true), CallbackDecision("POST", 1, 1, true, true), CallbackDecision("GET", 1, 1, false, true)} {
		if v != 400 {
			t.Fatal("格式错误优先")
		}
	}
}
