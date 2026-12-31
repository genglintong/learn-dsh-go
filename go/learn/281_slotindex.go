package learn

import "strconv"

func SlotIndex(key string, size int, directSet bool) (int, bool) {
	i, err := strconv.Atoi(key)
	if err != nil || i < 0 || strconv.Itoa(i) != key {
		return -1, false
	}
	if i < size {
		return i, true
	}
	if i == size && directSet {
		return i, true
	}
	return -1, false
}
