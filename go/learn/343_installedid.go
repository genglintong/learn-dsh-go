package learn

func ChangedDependency(old, next map[string]string, known string) string {
	var changes []string
	for name, value := range next {
		if prior, ok := old[name]; !ok || value != prior {
			changes = append(changes, name)
		}
	}
	if len(changes) == 1 {
		return changes[0]
	}
	if len(changes) == 0 {
		if _, ok := next[known]; ok {
			return known
		}
	}
	return ""
}
