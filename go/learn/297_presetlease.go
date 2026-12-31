package learn

func PinPreset(refs int, exists, broken bool) (int, bool) {
	if !exists || broken {
		return refs, false
	}
	return refs + 1, true
}
