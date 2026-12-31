package learn

func FirstModels(ids []string) ([]string, int) {
	seen := map[string]bool{}
	var kept []string
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		kept = append(kept, id)
	}
	return kept, len(ids) - len(kept)
}
