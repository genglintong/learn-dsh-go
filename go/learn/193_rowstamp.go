package learn

func HasCheckpointCell(version, seq int, hasValue bool) bool {
	if version < 0 || seq < -1 {
		return false
	}
	return hasValue
}
