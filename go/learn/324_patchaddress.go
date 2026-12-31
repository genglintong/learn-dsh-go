package learn

func PatchPermission(protected bool, count int, matched, direct bool) string {
	if protected {
		return "保护"
	}
	if count != 1 || !matched || !direct {
		return "不明确"
	}
	return "允许"
}
