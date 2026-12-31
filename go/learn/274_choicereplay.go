package learn

func ReopenChoice(resume bool, waiting, used, fallback string) string {
	if resume {
		if waiting != "" {
			return waiting
		}
		if used != "" {
			return used
		}
	}
	return fallback
}
