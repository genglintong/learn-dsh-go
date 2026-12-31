package learn

import "slices"

// RequestSlot accepts a positive quota and monotonic millisecond readings.
// A nonzero delay means the caller must wake up and try again.
func RequestSlot(starts []int, now, quota int, canceled bool) ([]int, int) {
	if canceled {
		return starts, -1
	}
	for len(starts) > 0 && starts[0] < now-1000 {
		starts = starts[1:]
	}
	if len(starts) < quota {
		return append(slices.Clone(starts), now), 0
	}
	return starts, starts[0] + 1001 - now
}
