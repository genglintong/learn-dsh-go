package learn

import (
	"testing"
)

func Test312Base(t *testing.T) {
	for _, v := range []string{"https://BOX.example.org/store", "https://box.example.org/store/"} {
		if RegistryBase(v) != "https://box.example.org/store/" {
			t.Fatal("统一入口格式")
		}
	}
	for _, v := range []string{"relative", "file:///box", "https://box.example.org/?data=invalid"} {
		if RegistryBase(v) != "" {
			t.Fatal("地址没有通过验证")
		}
	}
}
