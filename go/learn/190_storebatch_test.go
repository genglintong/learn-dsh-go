package learn

import (
	"slices"
	"testing"
)

func Test190Unique(t *testing.T) {
	have := map[string]bool{"A": true, "B": true}
	got := PresentOnce(have, []string{"B", "X", "B", "A"})
	if !slices.Equal(got, []string{"B", "A"}) || len(have) != 2 {
		t.Fatal(got)
	}
	if len(PresentOnce(have, []string{"X"})) != 0 {
		t.Fatal("不应写盘")
	}
}
