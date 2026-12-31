package learn

func FormReply(namespace string, conflict, rejected, visible bool) string {
	if namespace == "" {
		return "gateway/bad-request"
	}
	if conflict {
		return "settings/conflict"
	}
	if rejected {
		return "settings/rejected"
	}
	if !visible {
		return "gateway/internal"
	}
	return "已保存"
}
