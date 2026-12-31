package headless

import (
	"testing"
)

func TestDeep385Prefix(t *testing.T) {
	for n, want := range map[int]string{0: "", 2: "", 3: "货", 4: "货", 5: "货", 6: "货架", 8: "货架"} {
		clipped := false
		if got := cut("货架", n, &clipped); got != want || clipped != (n < 6) {
			t.Error(n, got)
		}
	}
	prior := true
	cut("短", 4, &prior)
	if !prior {
		t.Error("后一个短值不能撤销先前的截断标记")
	}
}
