package learn

func RecordFate(envelope, valid, allowBackup bool) string {
	if !envelope {
		return "skip"
	}
	if valid {
		return "use"
	}
	if allowBackup {
		return "backup"
	}
	return "stop"
}
