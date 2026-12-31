package learn

func LoginWindow(limit, spent, offered int) int {
	remaining := limit - spent
	if remaining <= 0 || offered <= 0 {
		return 0
	}
	if offered < remaining {
		return offered
	}
	return remaining
}
