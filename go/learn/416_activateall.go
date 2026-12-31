package learn

import "slices"

// CommitSelection 的检查范围是本次新增的插件包。任何一个不能用都不写选择列表。
func CommitSelection(current, next, added []string, check func(string) error, save func([]string) error) (changed bool, err error) {
	for _, name := range added {
		if e := check(name); e != nil {
			return false, e
		}
	}
	if slices.Equal(current, next) {
		return false, nil
	}
	if e := save(slices.Clone(next)); e != nil {
		return false, e
	}
	return true, nil
}
