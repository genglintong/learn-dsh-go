package learn

// A loaded set belongs to one agent. The caller publishes a fresh
// snapshot at the next model step.
func LoadSelection(offered, loaded map[string]bool, names []string) (added, present []string, ok bool) {
	if len(names) == 0 {
		return nil, nil, false
	}
	for _, name := range names {
		if !offered[name] {
			return nil, nil, false
		}
	}
	seen := map[string]bool{}
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		if loaded[name] {
			present = append(present, name)
			continue
		}
		loaded[name] = true
		added = append(added, name)
	}
	return added, present, true
}
