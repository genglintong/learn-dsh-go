package learn

func CommitPrice(current, next int, save func(int) error) (int, bool) {
	if save(next) != nil {
		return current, false
	}
	return next, true
}
