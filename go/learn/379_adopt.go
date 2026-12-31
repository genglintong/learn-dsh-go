package learn

func AdoptRun(origin, cwd, preset string, child bool) string {
	if child {
		return "子会话"
	}
	if origin == "" || origin != cwd {
		return "目录不符"
	}
	if preset != "" {
		return "缺少预设"
	}
	return "接管"
}
