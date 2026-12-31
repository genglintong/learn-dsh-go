package learn

func StopInstall(present, applying, settled bool) string {
	if !present {
		return "没有运行"
	}
	if applying {
		return "为时已晚"
	}
	if !settled {
		return "等待清理"
	}
	return "已取消"
}
