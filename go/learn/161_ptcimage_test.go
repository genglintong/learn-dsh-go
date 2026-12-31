package learn

import (
	"slices"
	"testing"
)

func Test161Image(t *testing.T) {
	got := GroupOutput([]Shown{{Text: "6"}, {Text: "×7"}, {Image: "unit"}, {Image: "line"}, {Text: "42"}})
	if !slices.Equal(got, []string{"6×7", "[unit]", "[line]", "42"}) {
		t.Fatal(got)
	}
	if len(GroupOutput(nil)) != 0 {
		t.Fatal("empty")
	}
}
