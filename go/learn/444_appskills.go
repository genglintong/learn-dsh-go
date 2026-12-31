package learn

func MenuSkills(cards bool, off map[string]bool) []string {
	names := []string{"文档"}
	if !off["skill-office"] {
		names = append(names, "办公")
	}
	if !cards || off["action-cards"] {
		return names
	}
	if !off["plugin-recommendations"] {
		names = append(names, "插件")
	}
	if !off["creation-recommendations"] {
		names = append(names, "页面")
	}
	return names
}
