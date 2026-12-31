package learn

// ReturnClaims returns the prefix to put back in next-turn. The caller
// has established that the proposed step never opened.
func ReturnClaims(claimed, nextTurn, nextStep []string) []string {
	queued := make(map[string]bool)
	for _, q := range [][]string{nextTurn, nextStep} {
		for _, id := range q {
			queued[id] = true
		}
	}
	var prefix []string
	for _, id := range claimed {
		if !queued[id] {
			prefix = append(prefix, id)
			queued[id] = true
		}
	}
	return prefix
}
