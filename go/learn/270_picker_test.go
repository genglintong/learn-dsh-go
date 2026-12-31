package learn

import (
	"slices"
	"testing"
)

func Test270Groups(t *testing.T) {
	ids := []string{"team", "api", "proxy", "local", "offline"}
	visible, failures := PickerGroups(ids, map[string]int{"team": 2, "api": 0, "proxy": -1, "local": 1})
	if !slices.Equal(visible, []string{"team", "local"}) || !slices.Equal(failures, []string{"proxy", "offline"}) {
		t.Fatal("空目录应隐藏，失败项应单列，成功项要保序")
	}
}
