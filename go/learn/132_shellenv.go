package learn

func PowerEnv(env map[string]string) map[string]string {
	// This input has already passed the host's allowlist.
	next := make(map[string]string)
	for key, value := range env {
		if key == "PS1" || key == "PROMPT_COMMAND" {
			continue
		}
		next[key] = value
	}
	next["NO_COLOR"] = "1"
	return next
}
