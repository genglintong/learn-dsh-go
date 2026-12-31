package learn

import "strconv"

// ConfigRefs 用 map 的第二个返回值区分“已知没有 Config”和“完全未知”。
// 编号按声明第一次出现的次序分配，不能按 map 遍历顺序编号。
func ConfigRefs(names []string, declared map[string]bool) ([]string, bool) {
	refs := map[string]string{}
	var result []string
	complete := true
	for _, name := range names {
		hasConfig, known := declared[name]
		if !known {
			complete = false
		}
		key := "unknownConfig"
		if hasConfig {
			if _, seen := refs[name]; !seen {
				refs[name] = "config" + strconv.Itoa(len(refs))
			}
			key = refs[name]
		}
		result = append(result, key)
	}
	return result, complete
}
