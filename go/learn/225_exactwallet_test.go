package learn

import (
	"testing"
)

func Test225Wallet(t *testing.T) {
	for _, v := range []string{"1.00000000000000001", "-.5e-2", "-12.", "2E+3"} {
		if WalletText("CNY", v) != v {
			t.Fatal("小数文本不能被改写")
		}
	}
	for _, v := range []string{"", "3e", " 3", "NaN", "Infinity", "+3"} {
		if WalletText("USD", v) != "" {
			t.Fatal("格式损坏")
		}
	}
	if WalletText("ABC", "2") != "" {
		t.Fatal("未知币种")
	}
}
