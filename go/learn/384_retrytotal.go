package learn

// 每一行是一轮尝试中先后收到的累计样本。
func AttemptTotal(attempts [][]int) (int, bool) {
	total := 0
	for _, samples := range attempts {
		if len(samples) == 0 {
			return 0, false
		}
		total += samples[len(samples)-1]
	}
	return total, len(attempts) > 0
}
