package discovery

import (
	"strings"
	"testing"
)

func TestDeep235Display(t *testing.T) {
	family := "👩‍💻"
	if v, ok := badgeText("  " + strings.Repeat(family, 12) + " "); !ok || v != strings.Repeat(family, 12) {
		t.Fatal("一个可见符号可能跨多个码点")
	}
	for _, v := range []string{"\u200b", "\ufe0f", "\u2029", "x\u2069", "x\t", " ", strings.Repeat(family, 13)} {
		if _, ok := badgeText(v); ok {
			t.Fatal("标签不可显示或过长")
		}
	}
}
