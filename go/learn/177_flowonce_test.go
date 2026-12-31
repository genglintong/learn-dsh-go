package learn

import (
	"testing"
)

func Test177Receipt(t *testing.T) {
	for _, p := range [][2]bool{{false, false}, {false, true}, {true, false}, {true, true}} {
		first, second := CollectReturn("42", p[0], p[1])
		if second != "" || ((first == "42") == (p[0] && p[1])) {
			t.Fatal(p, first, second)
		}
	}
}
