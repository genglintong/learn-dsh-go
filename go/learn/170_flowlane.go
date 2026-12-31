package learn

import "slices"

func AdvanceLane(entered []int, ready []int) []int {
	next := slices.Clone(entered)
	for _, lane := range ready {
		if lane < 0 || lane >= len(next) {
			continue
		}
		next[lane]++
	}
	return next
}
