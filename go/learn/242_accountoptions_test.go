package learn

import (
	"testing"
)

func Test242Timing(t *testing.T) {
	if !ReadTiming(5000, 600000) || !ReadTiming(.5, 0) {
		t.Fatal("零缓存寿命合法")
	}
	if ReadTiming(0, 600) || ReadTiming(-1, 0) || ReadTiming(10, -1) || ReadTiming(2, .5) || ReadTiming(1<<31, 5) {
		t.Fatal("两个时限的单位和边界不同")
	}
}
