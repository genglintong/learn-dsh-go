package learn

import "strconv"

// fixed includes both brackets but neither the events nor the throughSeq digits.
func LogPrefix(start, fixed, limit int, sizes []int) int {
	used := fixed
	for i, size := range sizes {
		if i > 0 {
			used++
		}
		used += size
		digits := len(strconv.Itoa(start + i))
		if used+digits > limit {
			return i
		}
	}
	return len(sizes)
}
