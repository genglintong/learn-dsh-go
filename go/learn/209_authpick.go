package learn

func ResolveChoice(states []string) string {
	for _, state := range states {
		switch state {
		case "absent":
			continue
		case "api-key", "account":
			return state
		default:
			return "blocked"
		}
	}
	return "missing"
}
