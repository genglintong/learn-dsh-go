package learn

func RepairOption(hadLock bool) string {
	if hadLock {
		return "--frozen-lockfile"
	}
	return "--config.lockfile=false"
}
