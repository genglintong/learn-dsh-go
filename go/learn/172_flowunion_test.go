package learn

import (
	"testing"
)

func Test172Union(t *testing.T) {
	if !SingleBranch([]bool{false, true, false}) {
		t.Fatal("应接受唯一命中")
	}
	if SingleBranch([]bool{true, true}) || SingleBranch([]bool{false, false}) || SingleBranch(nil) {
		t.Fatal("歧义或无命中")
	}
}
