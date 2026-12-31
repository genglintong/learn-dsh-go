package learn

import "slices"

// ManagementPlan 的第二个返回值表示是否需要初始化。调用方已经持有写锁。
func ManagementPlan(name string, exists bool, templates map[string][]string) ([]string, bool) {
	if exists {
		return nil, false
	}
	selected, known := templates[name]
	if !known {
		return []string{"base"}, true
	}
	return slices.Clone(selected), true
}
