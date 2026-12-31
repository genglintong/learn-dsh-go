package learn

import (
	"slices"
	"testing"
)

func Test191Restore(t *testing.T) {
	keys := []string{"A", "B", "C"}
	move := func(k string) bool { return k != "C" }
	var tried []string
	restore := func(k string) bool { tried = append(tried, k); return k != "B" }
	if StageDelete(keys, move, restore) != "unknown" || !slices.Equal(tried, []string{"B", "A"}) {
		t.Fatal(tried)
	}
	ok := func(string) bool { return true }
	if StageDelete(keys, move, ok) != "rollback" || StageDelete(keys, ok, restore) != "commit" || len(tried) != 2 {
		t.Fatal("错误的提交边界")
	}
}
