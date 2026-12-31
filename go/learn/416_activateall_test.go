package learn

import (
	"errors"
	"slices"
	"testing"
)

func Test416CommitSelection(t *testing.T) {
	for _, tc := range []struct {
		foreign, same, fail bool
		writes              int
		changed             bool
	}{
		{true, false, false, 0, false}, {false, true, false, 0, false},
		{false, false, true, 1, false}, {false, false, false, 1, true},
	} {
		current := []string{"base"}
		next := []string{"base", "stock", "receipt"}
		if tc.same {
			current = slices.Clone(next)
		}
		var actions []string
		writes := 0
		check := func(name string) error {
			actions = append(actions, name)
			if tc.foreign && name == "receipt" {
				return errors.New("wrong platform")
			}
			return nil
		}
		save := func(items []string) error {
			if !slices.Equal(actions, next[1:]) || !slices.Equal(items, next) {
				t.Error("必须检查完本批新增项再整批写入")
			}
			writes++
			items[0] = "other"
			if tc.fail {
				return errors.New("read only")
			}
			return nil
		}
		changed, err := CommitSelection(current, next, next[1:], check, save)
		if changed != tc.changed || writes != tc.writes || (err != nil) != (tc.fail || tc.foreign) || next[0] != "base" || !slices.Equal(actions, []string{"stock", "receipt"}) {
			t.Errorf("检查 %v，写入 %d 次，已保存 %t", actions, writes, changed)
		}
	}
}
