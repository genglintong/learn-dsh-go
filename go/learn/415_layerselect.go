package learn

import "slices"

// PlanBundles 中 before、after 分别是安装前后的直接依赖列表。
// selected 是包管理器返回后清单中保存的启用顺序。bundle 只查询声明。
func PlanBundles(before, after, selected []string, bundle func(string) bool) []string {
	var next []string
	for _, name := range selected {
		listed := slices.Contains(after, name)
		if !listed && !slices.Contains(before, name) || listed && bundle(name) {
			next = append(next, name)
		}
	}
	for _, name := range after {
		if slices.Contains(before, name) || slices.Contains(next, name) {
			continue
		}
		if bundle(name) {
			next = append(next, name)
		}
	}
	return next
}
