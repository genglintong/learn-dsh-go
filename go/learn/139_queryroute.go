package learn

import "strings"

func CommandRoute(builtin, args string) string {
	hasArgs := strings.TrimSpace(args) != ""
	switch builtin {
	case "compact":
		if hasArgs {
			return "prompt"
		}
	case "permission":
		if !hasArgs {
			return "prompt"
		}
	case "goal", "plan":
	default:
		return "prompt"
	}
	return "command"
}
