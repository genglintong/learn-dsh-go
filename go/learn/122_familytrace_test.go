package learn

import (
	"slices"
	"testing"
)

func Test122Ancestry(t *testing.T) {
	p := map[string]string{"math": "price", "price": "lead", "lead": ""}
	a, state := TraceParents(p, "math")
	if state != "complete" || !slices.Equal(a, []string{"price", "lead"}) {
		t.Fatal(a, state)
	}
	delete(p, "lead")
	a, state = TraceParents(p, "math")
	if state != "missing" || !slices.Equal(a, []string{"price"}) {
		t.Fatal(a, state)
	}
	p["lead"] = "math"
	if a, state = TraceParents(p, "math"); state != "cycle" || len(a) != 0 {
		t.Fatal(a, state)
	}
}
