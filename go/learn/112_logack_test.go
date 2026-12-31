package learn

import (
	"testing"
)

func Test112ConfirmedLog(t *testing.T) {
	a := []LogAck{{"pen", 4, 10, 9}, {"pen", 4, 19, 18}, {"pen", 4, 20, 9}, {"fork", 4, 24, 23}, {"pen", 3, 26, 25}, {"pen", 4, 27, 27}}
	for i, want := range []int{-1, 9, 18, 18, 18, 18, 18} {
		if got := ConfirmedLog("pen", 4, a[:i]); got != want {
			t.Fatalf("前 %d 条回执的确认位置应为 %d，得到 %d", i, want, got)
		}
	}
}
