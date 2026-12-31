package learn

import (
	"testing"
)

func Test294Choose(t *testing.T) {
	ids := []string{"store", "gift"}
	for _, v := range [][4]string{{"store", "gift", "gift", "store"}, {"", "gift", "store", "gift"}, {"", "", "store", "store"}, {"old", "gift", "store", "未找到"}, {"", "", "", "未指定"}} {
		if got := ResolvePresetID(v[0], v[1], v[2], ids); got != v[3] {
			t.Fatal("首个非空名称决定结果", got)
		}
	}
}
