package learn

func RestoreAction(before, after *string) string {
	if before == nil && after == nil {
		return "保持"
	}
	if before == nil {
		return "删除新增文件"
	}
	if after == nil || *after != *before {
		return "写回原文"
	}
	return "保持"
}
