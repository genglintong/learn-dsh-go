package learn

import (
	"testing"
)

func Test327Bounds(t *testing.T) {
	low, high := "v0.2.0-0", "v0.3.0-0"
	for _, v := range []string{low, "v0.2.0-alpha", "v0.2.3", "v0.2.9+test"} {
		if !InVersionWindow(v, low, high) {
			t.Fatal("应在范围内", v)
		}
	}
	for _, v := range []string{high, "v0.3.0-alpha", "v0.1.9", "next"} {
		if InVersionWindow(v, low, high) {
			t.Fatal("不得放宽到下一个系列", v)
		}
	}
}
