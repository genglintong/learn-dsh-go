package learn

func StageFactories(active []string, changed map[string]bool, broken string) ([]string, bool) {
	var prepared []string
	seen := map[string]bool{}
	for _, name := range active {
		if seen[name] || !changed[name] {
			continue
		}
		if name == broken {
			return nil, false
		}
		seen[name] = true
		prepared = append(prepared, name)
	}
	return prepared, true
}
