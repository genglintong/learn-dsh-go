package learn

// ChooseDump 接受已识别的导出种类。空串表示启动应用。
// 三个简写分别表示有效 YAML、仅包层 YAML 和 JSON Schema。
func ChooseDump(modes []string, patches, appArgs int) (string, bool) {
	chosen := ""
	for _, mode := range modes {
		if mode != "effective" && mode != "default" && mode != "schema" {
			return "", false
		}
		if chosen != "" && chosen != mode {
			return "", false
		}
		chosen = mode
	}
	if chosen != "" && appArgs > 0 {
		return "", false
	}
	if chosen == "default" && patches > 0 {
		return "", false
	}
	return chosen, true
}
