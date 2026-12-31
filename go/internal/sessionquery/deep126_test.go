package sessionquery

import (
	"testing"
)

func TestDeep126OuterConditions(t *testing.T) {
	var ranges, both Filters
	for i := 0; i < 7; i++ {
		ranges = append(ranges, Object{"kind": "time", "from": 1, "to": 3})
	}
	for i := 0; i < 20; i++ {
		both = append(both, Object{"kind": "availability", "values": []any{"live", "persisted"}})
	}
	if !Fits(false, ranges, both) || Fits(true, ranges) {
		t.Fatal("range ends and session equality")
	}
	values := make([]any, 32755)
	for i := range values {
		values[i] = "a"
	}
	if Fits(false, Filters{{"kind": "id", "values": values}}) {
		t.Fatal("one parameter over")
	}
	values[0] = nil
	if !Fits(false, Filters{{"kind": "parent", "values": values}}) {
		t.Fatal("IS NULL binds no extra parameter")
	}
}
