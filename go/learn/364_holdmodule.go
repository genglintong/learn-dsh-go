package learn

func ReplacementReason(usesHost bool, owners []string) string {
	if usesHost {
		return "host-module"
	}
	for _, id := range owners {
		if id == "" {
			return "unmanaged-plugin"
		}
	}
	return ""
}
