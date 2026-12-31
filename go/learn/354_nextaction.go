package learn

func ManagerAdvice(application, code, kind string) string {
	switch application {
	case "applied":
		return ""
	case "restart-required":
		return "重启"
	case "overridden":
		return "检查更高优先级"
	case "cancelled":
		return "确认已还原"
	}
	if code == "unknown-plugin" {
		return "重新列出条目"
	}
	if code == "operation-error" && kind == "disk-full" {
		return "释放磁盘空间"
	}
	return "检查诊断"
}
