package learn

func PresentOnce(present map[string]bool, requested []string) []string {
	seen := map[string]bool{}
	var batch []string
	for _, key := range requested {
		if !present[key] || seen[key] {
			continue
		}
		seen[key] = true
		batch = append(batch, key)
	}
	return batch
}
