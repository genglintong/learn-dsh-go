package learn

func MovedBundle(before, next map[string]string) bool {
	for name, dir := range next {
		if old, ok := before[name]; ok && old != dir {
			return true
		}
	}
	return false
}
