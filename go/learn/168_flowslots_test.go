package learn

import (
	"testing"
)

func Test168Slots(t *testing.T) {
	for _, x := range [][3]int{{1, 0, 1}, {8, 0, 6}, {36, 0, 16}, {2, 21, 21}} {
		if got := AgentSlots(x[0], x[1]); got != x[2] {
			t.Fatal(x, got)
		}
	}
}
