package learn

// Each cost already includes the preceding newline. The surrounding notice
// is already reserved. Return the contiguous range [lo, hi) of whole lines.
func AroundOpen(cost []int, first, room int) (lo, hi int) {
	if first < 0 || first >= len(cost) || room < cost[first] {
		return 0, 0
	}
	lo, hi = first, first+1
	room -= cost[first]
	if lo > 0 && cost[lo-1] <= room {
		lo--
		room -= cost[lo]
	}
	for hi < len(cost) && cost[hi] <= room {
		room -= cost[hi]
		hi++
	}
	for lo > 0 && cost[lo-1] <= room {
		lo--
		room -= cost[lo]
	}
	return lo, hi
}
