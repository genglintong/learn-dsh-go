package plugin

import (
	"math"
	"testing"
)

func TestDeep351Window(t *testing.T) {
	for _, a := range []Fields{{"offset": -1.0}, {"offset": 1.5}, {"limit": 0.5}, {"limit": 101.0}, {"limit": 0.0}, {"offset": "1"}, {"limit": math.NaN()}} {
		if _, ok := ParseWindow(a); ok {
			t.Fatal("不能截断不合法的页码")
		}
	}
	w, ok := ParseWindow(Fields{})
	if !ok || w != (Window{0, 25}) {
		t.Fatal("默认 25 条")
	}
	w, ok = ParseWindow(Fields{"offset": 1e100, "limit": 100.0})
	if !ok || w != (Window{1e100, 100}) {
		t.Fatal("大偏移量在切片前仍是浮点数")
	}
}
