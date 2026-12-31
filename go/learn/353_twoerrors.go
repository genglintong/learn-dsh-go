package learn

func ManagementReply(target string, enabled *bool, known bool) string {
	if target == "" || enabled == nil {
		return "INVALID_ARGS"
	}
	if !known {
		return "unknown-plugin"
	}
	if *enabled {
		return "enable"
	}
	return "disable"
}
