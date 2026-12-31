package learn

import (
	"slices"
	"testing"
)

func Test263Owned(t *testing.T) {
	rows := []PluginLine{{"a", false}, {"b", true}, {"a", true}, {"b", false}, {"a", false}, {"c", false}}
	got, ok := RemoveOwned("a", rows)
	if !ok || !slices.Equal(got, []PluginLine{rows[1], rows[3], rows[5]}) {
		t.Fatal("插入和散落的修改要一起撤回")
	}
	if keep, ok := RemoveOwned("c", rows); ok || !slices.Equal(keep, rows) {
		t.Fatal("只修改过的条目不能删除")
	}
}
