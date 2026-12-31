package learn

import (
	"testing"
)

func Test129Winners(t *testing.T) {
	rows := []MatchRow{{"y", 1, 5, 20, 3}, {"b", 1, 5, 20, 4}, {"b", 1, 5, 20, 8}, {"x", 1, 7, 30, 2}, {"a", 2, 18, 10, 0}, {"a", 1, 5, 50, 5}, {"z", 1, 5, 21, 0}}
	got := BestDocuments(rows)
	if len(got) != 5 {
		t.Fatal(got)
	}
	for i, id := range []string{"a", "z", "b", "y", "x"} {
		if got[i].ID != id {
			t.Fatal(got)
		}
	}
	if got[2].Seq != 8 || rows[0].ID != "y" {
		t.Fatal(got)
	}
}
