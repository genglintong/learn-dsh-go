package learn

import (
	"testing"
)

func Test206Value(t *testing.T) {
	if !HeaderReady("  price!\n") {
		t.Fatal("先去首尾空白")
	}
	for _, s := range []string{"", " ", "two words", "a\nb", "价", "x\x7f"} {
		if HeaderReady(s) {
			t.Fatal("不能作为请求头值")
		}
	}
}
