package learn

import (
	"slices"
	"testing"
)

func Test146Display(t *testing.T) {
	got := DisplayKeys([]string{"z", "01", "11", "8", "4294967295", "z", "a", "0"})
	if !slices.Equal(got, []string{"0", "8", "11", "z", "01", "4294967295", "a"}) {
		t.Fatal(got)
	}
}
