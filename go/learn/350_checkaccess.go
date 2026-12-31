package learn

func ManageAccess(mode, answer string) string {
	if mode == "danger-full-access" {
		return "allowed"
	}
	switch answer {
	case "":
		return "ask"
	case "allowed-once":
		return "allowed"
	case "rejected", "cancelled":
		return answer
	default:
		return "unavailable"
	}
}
