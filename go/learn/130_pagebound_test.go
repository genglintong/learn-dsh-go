package learn

import (
	"testing"
)

func Test130Bounds(t *testing.T) {
	mark := PageMark{"alpha/apple", 8, 2}
	if n, s := ContinuePage(mark, "alpha/apple", 8); s != "ok" || n != 2 {
		t.Fatal(n, s)
	}
	if _, s := ContinuePage(mark, "alpha/apple", 9); s != "stale" {
		t.Fatal(s)
	}
	if _, s := ContinuePage(mark, "beta/apple", 9); s != "invalid" {
		t.Fatal(s)
	}
}
