package learn

import (
	"testing"
)

func Test229Delay(t *testing.T) {
	for i, want := range []int{0, 10, 20, 40, -1} {
		if LogoutSchedule(i, 3, 10) != want {
			t.Fatal("第几次等待", i, want)
		}
	}
	if LogoutSchedule(1, 0, 10) != -1 {
		t.Fatal("零次重试也能发第一次")
	}
}
