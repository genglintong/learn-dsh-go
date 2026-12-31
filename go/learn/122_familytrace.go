package learn

func TraceParents(parents map[string]string, id string) ([]string, string) {
	seen := map[string]bool{id: true}
	var ancestors []string
	for {
		parent, ok := parents[id]
		if !ok {
			return ancestors, "missing"
		}
		if parent == "" {
			return ancestors, "complete"
		}
		if seen[parent] {
			return nil, "cycle"
		}
		if _, ok = parents[parent]; !ok {
			return ancestors, "missing"
		}
		ancestors = append(ancestors, parent)
		seen[parent] = true
		id = parent
	}
}
