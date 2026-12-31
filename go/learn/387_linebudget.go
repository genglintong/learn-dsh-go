package learn

// 三种候选均已编码为 JSON，但还没写行尾换行。
func LineBudget(full, scalars, kind string, limit int) string {
	if len(full)+1 <= limit {
		return full
	}
	if len(scalars)+1 <= limit {
		return scalars
	}
	if len(kind)+1 <= limit {
		return kind
	}
	return ""
}
