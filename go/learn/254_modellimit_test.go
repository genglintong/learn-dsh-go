package learn

import (
	"testing"
)

func Test254Source(t *testing.T) {
	for _, row := range [][4]int{{0, 1200, 2048, 1200}, {0, 0, 2048, 2048}, {3360, 1200, 2048, 3360}, {1200, 1200, 2048, 1200}} {
		got, flag := OutputCap(row[0], row[1], row[2])
		if got != row[3] || flag != (row[0] == 0) {
			t.Fatal("值与来源都要匹配", row)
		}
	}
}
