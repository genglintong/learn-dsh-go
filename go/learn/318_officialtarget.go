package learn

func BundleLocation(workspace bool, matches int, built, patches bool) string {
	if !workspace {
		return "发行包"
	}
	if matches != 1 || !built || !patches {
		return "停止"
	}
	return "工作区链接"
}
