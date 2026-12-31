package learn

import (
	"slices"
	"testing"
)

func Test450PresentDesk(t *testing.T) {
	for _, ex := range []struct {
		second   string
		ok, want bool
	}{{"file", true, true}, {"missing", true, false}, {"link", true, false}, {"file", false, false}} {
		names := []string{"price", "receipt"}
		calls := 0
		var result []string
		done := PresentDesk(names, map[string]string{"price": "file", "receipt": ex.second}, ex.ok, func(batch []string) { calls++; result = batch })
		names[0] = "moved"
		if done != ex.want || !done && calls != 0 || done && (calls != 1 || !slices.Equal(result, []string{"price", "receipt"})) {
			t.Fatalf("交付 %v 次数 %d", result, calls)
		}
	}
}
