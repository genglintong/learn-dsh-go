package learn

import (
	"slices"
	"testing"
)

func Test154Scope(t *testing.T) {
	old := []string{"n", "price", "qty"}
	got := ScopeInputs(old, []string{"price", "next"})
	if !slices.Equal(got, []string{"n", "qty"}) || len(ScopeInputs(old, old)) != 0 {
		t.Fatal(got)
	}
	got[0] = "new"
	if old[0] != "n" {
		t.Fatal("old changed")
	}
}
