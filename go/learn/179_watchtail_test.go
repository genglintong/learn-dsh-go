package learn

import (
	"testing"
)

func Test179Prefix(t *testing.T) {
	for _, from := range []int{0, 6, 7, 8, 15} {
		at, lost := LostPrefix(15, []string{"🍐", "BCDE"}, from)
		if at != 7 || lost != (from < 7) {
			t.Fatal(at, lost)
		}
	}
	if at, lost := LostPrefix(15, nil, 14); at != 15 || !lost {
		t.Fatal(at, lost)
	}
}
