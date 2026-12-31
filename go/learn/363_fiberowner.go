package learn

func ManagedAncestor(id string, parent map[string]string, managed, affected map[string]bool) string {
	seen := map[string]bool{}
	for id != "" && !seen[id] {
		if managed[id] && affected[id] {
			return id
		}
		seen[id] = true
		id = parent[id]
	}
	return ""
}
