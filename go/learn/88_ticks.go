package learn

// Arrivals are sorted. A negative result marks a reader waiting at
// disposal. A tick before admission cannot be saved for a later reader.
func DistributeTicks(arrivals []int, period, closeAt int) []int {
	result := make([]int, len(arrivals))
	for i := range result {
		result[i] = -1
	}
	next := 0
	if period <= 0 {
		return result
	}
	for tick := period; tick < closeAt && next < len(arrivals); tick += period {
		if arrivals[next] > tick {
			continue
		}
		result[next] = tick
		next++
	}
	return result
}
