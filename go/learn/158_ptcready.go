package learn

func ReadyPrefix(order []string, settled map[string]bool) []string {
	var ready []string
	for _, id := range order {
		if !settled[id] {
			break
		}
		ready = append(ready, id)
	}
	return ready
}
