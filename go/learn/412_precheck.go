package learn

// PreflightResult 只描述已经取得的证据。没有查到清单时不能跳过安装后校验。
type PreflightResult struct{ Known, Conflict, Exempt bool }

func FirstDenial(names []string, lookup func(string) PreflightResult) (string, bool) {
	for _, name := range names {
		info := lookup(name)
		if info.Known && info.Conflict && !info.Exempt {
			return name, true
		}
	}
	return "", false
}
