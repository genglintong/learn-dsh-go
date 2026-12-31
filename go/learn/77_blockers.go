package learn

// BlockerLoop tests a replacement list without editing the accepted graph.
// The existing dependencies are acyclic. Is there a new route back to id?
func BlockerLoop(graph map[string][]string, id string, proposed []string) bool {
	seen := make(map[string]bool)
	var reaches func(string) bool
	reaches = func(node string) bool {
		if node == id {
			return true
		}
		if seen[node] {
			return false
		}
		seen[node] = true
		for _, next := range graph[node] {
			if reaches(next) {
				return true
			}
		}
		return false
	}
	for _, dep := range proposed {
		if reaches(dep) {
			return true
		}
	}
	return false
}
