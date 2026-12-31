package learn

func PendingRefresh(pending, incoming string, identity bool) string {
	if incoming == "identity" && !identity {
		return pending
	}
	if incoming == "credentials-changed" {
		return incoming
	}
	if pending != "" {
		return pending
	}
	return "snapshot"
}
