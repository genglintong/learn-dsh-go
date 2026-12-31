package learn

import (
	"slices"
	"testing"
)

func Test158Order(t *testing.T) {
	ids := []string{"a", "b", "c"}
	done := map[string]bool{"b": true, "x": true}
	if len(ReadyPrefix(ids, done)) != 0 {
		t.Fatal("early commit")
	}
	done["a"] = true
	got := ReadyPrefix(ids, done)
	if !slices.Equal(got, []string{"a", "b"}) {
		t.Fatal(got)
	}
	done["c"] = true
	if !slices.Equal(ReadyPrefix(ids, done), ids) {
		t.Fatal("incomplete")
	}
}
