package credentials

import (
	"testing"
)

func TestDeep206Header(t *testing.T) {
	checked, e := Normalize("\ufeff  price!\n")
	if e != nil || checked != "price!" {
		t.Fatal("首尾空白")
	}
	for _, raw := range []string{" ", "a b", "价", "p\nq", "\u0085abc", "a\x7f"} {
		if got, e := Normalize(raw); e != ErrInvalid || got != "" {
			t.Fatal("异常时不能交出值")
		}
	}
}
