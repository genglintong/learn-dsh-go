package learn

func TryWindow(previous, window, pixels int, vision bool) (int, bool) {
	invalidBudget := pixels < 0 || pixels > 0 && !vision
	if window <= 0 || invalidBudget {
		return previous, false
	}
	return window, true
}
