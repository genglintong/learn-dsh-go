package learn

func RejectGeneration(sent, current int, stillSame bool) bool {
	if sent != current {
		return false
	}
	return stillSame
}
