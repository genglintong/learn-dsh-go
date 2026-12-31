package preset

import (
	"cmp"
	"testing"
)

func TestDeep293Compare(t *testing.T) {
	a, b := 0.0, 1.5
	ordered := []Metadata{{ID: "gift", Order: &a}, {ID: "store", Order: &a}, {ID: "box", Order: &b}, {ID: "bag"}, {ID: "book"}}
	for i, x := range ordered {
		for j, y := range ordered {
			if cmp.Compare(compareMetadata(x, y), 0) != cmp.Compare(i, j) {
				t.Fatal("排序不满足双向比较", i, j)
			}
		}
	}
}
