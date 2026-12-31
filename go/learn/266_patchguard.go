package learn

// Read, compose and compare are kept separate so neither check masks the other.
func CheckedEdit(before, proposed, effective, current string) (string, bool) {
	if proposed != effective {
		return current, false
	}
	if before != current {
		return current, false
	}
	return proposed, true
}
