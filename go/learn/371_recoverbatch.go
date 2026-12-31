package learn

func RestoreBatch(removed []string, replaced map[string]bool, failed string) []string {
	var actions []string
	for _, id := range removed {
		if replaced[id] {
			actions = append(actions, "stop-new "+id)
		}
		if id == failed {
			actions = append(actions, "inactive "+id)
			continue
		}
		actions = append(actions, "restore "+id)
	}
	return actions
}
