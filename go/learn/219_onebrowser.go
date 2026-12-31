package learn

func LoginAction(phase string) string {
	switch phase {
	case "initializing", "waiting-browser", "exchanging", "committing":
		return "join"
	default:
		return "new"
	}
}
