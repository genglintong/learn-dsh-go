package learn

import (
	"testing"
)

func Test126Budgets(t *testing.T) {
	for _, w := range []WhereCost{{Ends: 14}, {Within: true, Ends: 12, OneAvailability: 1}, {Lists: []int{32754}}} {
		if !FitsWhere(w) {
			t.Errorf("rejected %+v", w)
		}
	}
	for _, w := range []WhereCost{{Within: true, Ends: 14}, {Ends: 13, OneAvailability: 1, Lists: []int{0}}, {Lists: []int{32755}}} {
		if FitsWhere(w) {
			t.Errorf("accepted %+v", w)
		}
	}
}
