package learn

func CommitGate(active, mine int, cancelled, committing bool) string {
	if active != mine {
		return "过期"
	}
	if committing {
		return "等提交"
	}
	if cancelled {
		return "已取消"
	}
	return "提交"
}
