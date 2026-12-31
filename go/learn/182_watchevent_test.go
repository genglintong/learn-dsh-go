package learn

import (
	"slices"
	"testing"
)

func Test182Listener(t *testing.T) {
	before := []int{1, 2, 3}
	next := Unsubscribe(before, 2)
	after := Unsubscribe(next, 2)
	if !slices.Equal(after, []int{1, 3}) || !slices.Equal(before, []int{1, 2, 3}) {
		t.Fatal(before, after)
	}
	after[0] = 4
	if next[0] != 1 {
		t.Fatal("共享可变切片")
	}
}
