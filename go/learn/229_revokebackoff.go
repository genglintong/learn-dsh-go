package learn

func LogoutSchedule(attempt, maxRetries, base int) int {
	if attempt < 0 || attempt > maxRetries {
		return -1
	}
	if attempt == 0 {
		return 0
	}
	return base << (attempt - 1)
}
