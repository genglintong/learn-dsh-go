package learn

func StartupFailure(stage, code string, machine bool) string {
	safe := "无法启动"
	switch code {
	case "missing":
		safe = "会话不存在"
	case "flag":
		safe = "选项错误"
	}
	if !machine {
		return "stderr " + safe
	}
	if stage == "argv" {
		return "stdout " + safe
	}
	return "stdout + stderr " + safe
}
