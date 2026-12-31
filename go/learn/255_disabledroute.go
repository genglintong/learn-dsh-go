package learn

func ThinkingChoice(disabled bool, picked string) (string, bool) {
	if picked == "" {
		if disabled {
			return "off", true
		}
		return "high", true
	}
	if disabled && picked != "off" {
		return "", false
	}
	switch picked {
	case "off", "low", "high", "max":
		return picked, true
	}
	return "", false
}
