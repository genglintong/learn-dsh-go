package learn

import (
	"slices"
	"testing"
)

func Test448TypeShelf(t *testing.T) {
	rows := []DeskType{{"Line", []string{"Order", "Money"}}, {"Currency", nil}, {"Money", nil}, {"Order", []string{"Line"}}}
	got := TypeShelf(rows, "Order", "Money", "Order")
	if !slices.Equal(got, []string{"Line", "Money", "Order"}) {
		t.Fatalf("依赖集合及次序 %v", got)
	}
	if len(TypeShelf(rows, "MoneyExtra")) != 0 {
		t.Fatal("相似名称不应入选")
	}
}
