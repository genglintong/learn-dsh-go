package learn

func Reprice(saved, seen, base int, amounts []int) (int, bool) {
	next := seen + 1 - base
	if next < 0 || next > len(amounts) {
		if base != 0 {
			return 0, false
		}
		saved, next = 0, 0
	}
	for _, delta := range amounts[next:] {
		saved += delta
	}
	return saved, true
}
