package learn

func LiveTransition(current, desired string, enabled bool) []string {
	if !enabled {
		desired = ""
	}
	if current == desired {
		return nil
	}
	var actions []string
	if current != "" {
		actions = append(actions, "stop "+current)
	}
	if desired != "" {
		actions = append(actions, "start "+desired)
	}
	return actions
}
