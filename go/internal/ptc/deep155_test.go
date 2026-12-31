package ptc

import (
	"slices"
	"testing"
)

func TestDeep155Keys(t *testing.T) {
	allow := []string{"unit", "qty"}
	sink := []string{"qty"}
	got, ok := retainedKeys(allow, sink)
	sink[0] = "other"
	if !ok || !slices.Equal(got, []string{"qty"}) {
		t.Fatal(got)
	}
	for _, ids := range [][]string{{"next"}, {"unit", "unit"}, {"qty", "unit", "next"}} {
		if _, ok := retainedKeys(allow, ids); ok {
			t.Fatal("accepted", ids)
		}
	}
}
