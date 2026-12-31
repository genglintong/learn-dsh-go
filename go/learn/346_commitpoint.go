package learn

func StartApplying(cancelled, verified bool) bool {
	if cancelled {
		return false
	}
	if !verified {
		return false
	}
	return true
}
