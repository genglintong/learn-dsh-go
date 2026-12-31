package learn

import (
	"slices"
	"testing"
)

func Test152Entry(t *testing.T) {
	names := []string{"read", "bash"}
	if got := PublicEntry(false, true, true, names); !slices.Equal(got, []string{"run_code"}) {
		t.Fatal(got)
	}
	exposed := PublicEntry(true, false, true, names)
	if !slices.Equal(exposed, names) {
		t.Fatal(exposed)
	}
	names[0] = "hidden"
	if exposed[0] != "read" {
		t.Fatal("mutated")
	}
	for _, cfg := range [][3]bool{{true, true, true}, {false, false, true}, {false, true, false}} {
		if PublicEntry(cfg[0], cfg[1], cfg[2], names) != nil {
			t.Fatal(cfg)
		}
	}
}
