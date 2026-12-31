package learn

func CollectReturn(result string, inline, delivered bool) (string, string) {
	if inline && delivered {
		return "", ""
	}
	first := result
	result = ""
	return first, result
}
