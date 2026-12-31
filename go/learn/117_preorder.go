package learn

// Each list preserves the order of catalog events from exactly one parent.
func CatalogWalk(root string, children map[string][]string) []string {
	var out []string
	stack := []string{root}
	seen := map[string]bool{}
	for len(stack) > 0 {
		last := len(stack) - 1
		id := stack[last]
		stack = stack[:last]
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if id != root {
			out = append(out, id)
		}
		list := children[id]
		for i := len(list) - 1; i >= 0; i-- {
			stack = append(stack, list[i])
		}
	}
	return out
}
