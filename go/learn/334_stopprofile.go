package learn

func CanUninstall(removable, hot, started, active bool) bool {
	if !removable {
		return false
	}
	if !hot && started {
		return false
	}
	return !active
}
