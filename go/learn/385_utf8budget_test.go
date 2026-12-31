package learn

import (
	"testing"
)

func Test385UTF8(t *testing.T) {
	for n, want := range map[int]string{-1: "", 0: "", 2: "", 3: "货", 4: "货", 6: "货架", 7: "货架!"} {
		if got, cut := TrimPreview("货架!", n); got != want || cut != (n < 7) {
			t.Error(n, got, cut)
		}
	}
}
