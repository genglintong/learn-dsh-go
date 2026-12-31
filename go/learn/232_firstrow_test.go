package learn

import (
	"slices"
	"testing"
)

func Test232Order(t *testing.T) {
	ids := []string{"fast", "", "shop", "fast", "Shop", ""}
	kept, n := FirstModels(ids)
	if n != 3 || !slices.Equal(kept, []string{"fast", "shop", "Shop"}) {
		t.Fatal("保留首次出现的顺序和大小写")
	}
	if rows, n := FirstModels([]string{""}); len(rows) != 0 || n != 1 {
		t.Fatal("空目录要标出无效行")
	}
}
