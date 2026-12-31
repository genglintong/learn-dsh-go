package learn

import (
	"testing"
)

func Test187Stamps(t *testing.T) {
	for _, v := range []int{0, 1, 2, 3, 4, 5} {
		got := AcceptStamp(4, v, []int{1, 3})
		if got != (v == 4 || v == 1 || v == 3) {
			t.Fatal(v, got)
		}
	}
	if AcceptStamp(4, 3, nil) {
		t.Fatal("版本比当前小也需要声明")
	}
}
