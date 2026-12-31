package learn

func AllowPluginCall(host, configured bool, enabled *bool) string {
	if !host || !configured {
		return "无入口"
	}
	if enabled == nil {
		return "缺参数"
	}
	if *enabled {
		return "打开"
	}
	return "关闭"
}
