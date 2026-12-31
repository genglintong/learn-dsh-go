package learn

func LegacySection(key string, windows, claimed bool) string {
	if claimed {
		return ""
	}
	switch key {
	case "ui-developer-tools":
		return "ui-settings"
	case "ui-onboarding":
		return "ui-settings-general"
	case "shell":
		if windows {
			return "pwsh-sandbox"
		}
		return "bash-sandbox"
	default:
		return key
	}
}
