package learn

import (
	"testing"
)

func Test188SeedOnce(t *testing.T) {
	if !SeedFromLegacy(false, false, true) {
		t.Fatal("漏掉首次迁移")
	}
	for _, c := range [][3]bool{{true, false, true}, {false, true, true}, {true, true, true}, {false, false, false}} {
		if SeedFromLegacy(c[0], c[1], c[2]) {
			t.Fatal("重复导入或不兼容", c)
		}
	}
}
