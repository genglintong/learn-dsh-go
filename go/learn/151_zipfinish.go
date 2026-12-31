package learn

func ArchiveDecision(missing, started, verified, cancelled bool) string {
	if cancelled {
		return "abort"
	}
	if missing && !started {
		return "manifest"
	}
	if missing || !verified {
		return "abort"
	}
	return "publish"
}
