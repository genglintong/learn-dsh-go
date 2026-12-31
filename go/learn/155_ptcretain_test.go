package learn

import (
	"maps"
	"testing"
)

func Test155After(t *testing.T) {
	n := 0
	old := map[string]int{"n": 42, "price": 7}
	got := AfterProgram(old, map[string]*int{"n": &n, "price": nil, "x": nil})
	if !maps.Equal(got, map[string]int{"n": 0, "price": 7}) || old["n"] != 42 {
		t.Fatal(got)
	}
	if len(AfterProgram(nil, map[string]*int{"x": &n})) != 1 {
		t.Fatal("empty environment")
	}
}
