package learn

func ProveGrant(cancelled, failed, changed, present bool) string {
	if cancelled {
		return "已取消"
	}
	if failed {
		return "失败"
	}
	if !changed || !present {
		return "缺少提交证据"
	}
	return "授权成功"
}
