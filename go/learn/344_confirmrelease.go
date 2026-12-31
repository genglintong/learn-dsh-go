package learn

func ExpectedRelease(name, version, actual, found string, bundle bool) string {
	if name != actual || version != found {
		return "身份不符"
	}
	if !bundle {
		return "普通依赖"
	}
	return "继续检查"
}
