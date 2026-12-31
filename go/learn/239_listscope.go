package learn

func ReuseListing(before, after string, oldEpoch, nextEpoch int) bool {
	if before == "" || oldEpoch <= 0 || nextEpoch <= 0 {
		return false
	}
	return before == after && oldEpoch == nextEpoch
}
