package learn

import (
	"testing"
)

func Test194Life(t *testing.T) {
	a := LogBirth{23, "basket", false}
	if !SameGeneration(a, a) {
		t.Fatal("相同的头应能重用")
	}
	for _, b := range []LogBirth{{24, "basket", false}, {23, "other", false}, {23, "basket", true}} {
		if SameGeneration(a, b) {
			t.Fatal("同名会话的来源不同", b)
		}
	}
}
