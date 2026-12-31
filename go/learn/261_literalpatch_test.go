package learn

import (
	"testing"
)

func Test261Setting(t *testing.T) {
	for _, tag := range []string{"", "!!str", "!!js"} {
		v, symbol, ok := ReadSetting(tag, "2 + 3")
		if !ok || v != "2 + 3" || symbol != (tag == "!!js") {
			t.Fatal("符号与文字必须区分，不能计算表达式")
		}
	}
	if _, _, ok := ReadSetting("!other", "x"); ok {
		t.Fatal("本练习不支持这个标签")
	}
}
