package learn

// confirmed distinguishes a newly published empty catalog from no catalog.
// Keep each agent's selection in order and do not edit the old snapshot.
func KeepLoaded(selected map[string][]string, offered []string, confirmed bool) map[string][]string {
	available := map[string]bool{}
	for _, name := range offered {
		available[name] = true
	}
	next := make(map[string][]string, len(selected))
	for agent, names := range selected {
		kept := make([]string, 0, len(names))
		for _, name := range names {
			if !confirmed || available[name] {
				kept = append(kept, name)
			}
		}
		next[agent] = kept
	}
	return next
}
