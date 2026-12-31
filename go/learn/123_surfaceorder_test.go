package learn

import (
	"slices"
	"testing"
)

func Test123OnScreen(t *testing.T) {
	view := []int{5, 3, 7}
	got, ok := ReplaceSpan(view, 5, 3, 9, []int{3, 5})
	if !ok || !slices.Equal(got, []int{9, 7}) || !slices.Equal(view, []int{5, 3, 7}) {
		t.Fatal(got, ok, view)
	}
	if _, ok = ReplaceSpan(view, 3, 5, 9, []int{3, 5}); ok {
		t.Fatal("right before left")
	}
	if _, ok = ReplaceSpan(view, 5, 3, 9, []int{3}); ok {
		t.Fatal("missing 5")
	}
	if _, ok = ReplaceSpan(view, 0, 3, 9, []int{0, 3, 5}); ok {
		t.Fatal("already replaced")
	}
}
