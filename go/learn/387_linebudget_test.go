package learn

import (
	"testing"
)

func Test387Limit(t *testing.T) {
	for n, want := range map[int]string{7: "货架", 6: "货", 4: "货", 3: "x", 0: ""} {
		if got := LineBudget("货架", "货", "x", n); got != want {
			t.Error(n, got)
		}
	}
}
