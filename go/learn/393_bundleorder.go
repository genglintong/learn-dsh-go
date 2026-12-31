package learn

import "slices"

// MigrateBundles 用短名模拟模板升级。调用者还要用原列表判断是否写盘。
func MigrateBundles(profile string, selected []string) []string {
	legacy := []string{"base", "web-app", "headless"}
	if profile == "headless" && slices.Equal(legacy, selected) {
		return []string{"base", "headless"}
	}
	result := make([]string, 0, len(selected))
	for _, name := range selected {
		if name != "retired" {
			result = append(result, name)
		}
	}
	return result
}
