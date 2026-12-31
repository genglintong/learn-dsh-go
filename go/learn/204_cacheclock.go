package learn

func NextFlush(first, now, interval, count, limit int, turnEnd bool) int {
	if turnEnd || count >= limit {
		return now
	}
	deadline := first + interval
	return max(now, deadline)
}
