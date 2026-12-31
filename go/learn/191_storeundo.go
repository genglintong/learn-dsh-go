package learn

func StageDelete(keys []string, move, restore func(string) bool) string {
	for i, key := range keys {
		if move(key) {
			continue
		}
		outcome := "rollback"
		for j := i - 1; j >= 0; j-- {
			if !restore(keys[j]) {
				outcome = "unknown"
			}
		}
		return outcome
	}
	return "commit"
}
