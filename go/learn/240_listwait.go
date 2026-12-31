package learn

func ListingAction(signed, settled bool, age, maxAge int) string {
	if !signed {
		return "空目录"
	}
	if !settled {
		return "等待首轮"
	}
	if age >= maxAge {
		return "先返回再刷新"
	}
	return "立即返回"
}
