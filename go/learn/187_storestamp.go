package learn

func AcceptStamp(current, stored int, compatible []int) bool {
	if current == stored {
		return true
	}
	for _, old := range compatible {
		if stored == old {
			return true
		}
	}
	return false
}
