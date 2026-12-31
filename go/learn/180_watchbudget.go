package learn

func UnreadFloor(total, cursor, settled int) int {
	unseen := total - cursor
	if unseen > settled {
		return unseen
	}
	return settled
}
