package learn

type DeskType struct {
	Name string
	Refs []string
}

func TypeShelf(catalog []DeskType, roots ...string) []string {
	byName := map[string][]string{}
	for _, entry := range catalog {
		byName[entry.Name] = entry.Refs
	}
	queue := append([]string(nil), roots...)
	seen := map[string]bool{}
	for len(queue) > 0 {
		key := queue[0]
		queue = queue[1:]
		if seen[key] {
			continue
		}
		seen[key] = true
		queue = append(queue, byName[key]...)
	}
	var selected []string
	for _, d := range catalog {
		if seen[d.Name] {
			selected = append(selected, d.Name)
		}
	}
	return selected
}
