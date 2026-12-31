package learn

import (
	"testing"
)

func Test238ThreeSets(t *testing.T) {
	known := []string{"shop", "fast"}
	denied := map[string]string{"shop": "请升级"}
	for id, want := range map[string]string{"shop": "请升级", "fast": "沿用内建能力", "new": "可选", "outside": "直通"} {
		if ModelUse(id, []string{"new"}, known, denied) != want {
			t.Fatal("可见性与准入要分别判断")
		}
	}
}
