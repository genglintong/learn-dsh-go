package sessionquery

import (
	"slices"
	"testing"
)

func TestDeep123Span(t *testing.T) {
	e := Object{"sourceEventSeqs": []any{0, []any{2, 4}, 6}}
	a, err := expand(e, 7)
	if err != nil || !slices.Equal(a, []int{0, 2, 3, 4, 6}) {
		t.Fatal(a, err)
	}
	b, err := expand(e, 7)
	if err != nil || !slices.Equal(a, b) {
		t.Fatal("expanded coordinates must be stable")
	}
	for _, x := range []any{[]any{0, 0}, []any{1, []any{1, 4}}, []any{[]any{4, 3}}, []any{[]any{2, 7}}, []any{5, 1}} {
		if _, err := expand(Object{"sourceEventSeqs": x}, 7); err == nil {
			t.Fatal(x)
		}
	}
}
