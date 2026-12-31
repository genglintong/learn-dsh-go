package learn

import (
	"testing"
)

func Test236Limit(t *testing.T) {
	if n, p := ApplyListing(4096, 2048, 512, false); n != 2048 || p != 0 {
		t.Fatal("输出上限和图像预算是两件事")
	}
	if n, p := ApplyListing(0, 2048, 512, true); n != 2048 || p != 512 {
		t.Fatal("未声明时回退")
	}
	if n, _ := ApplyListing(90, 2048, 0, true); n != 90 {
		t.Fatal("遵守更小的上限")
	}
}
