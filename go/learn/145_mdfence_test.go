package learn

import (
	"testing"
)

func Test145Fence(t *testing.T) {
	for s, want := range map[string]int{"": 3, "a``": 3, "```": 4, "````x``": 5, "```\n```": 4} {
		if got := ResultFence(s); got != want {
			t.Fatal(got, want)
		}
	}
}
