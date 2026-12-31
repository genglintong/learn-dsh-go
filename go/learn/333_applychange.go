package learn

func ApplyReceipt(before, after string, hot, failed bool) (bool, string) {
	changed := before != after
	if failed {
		return changed, "失败"
	}
	if !hot {
		return changed, "需要重启"
	}
	return changed, "已生效"
}
