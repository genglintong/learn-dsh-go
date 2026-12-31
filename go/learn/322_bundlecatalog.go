package learn

func CatalogOrder(selected, installed, shipped []string) []string {
	var names []string
	seen := map[string]bool{}
	for _, list := range [][]string{selected, installed, shipped} {
		for _, name := range list {
			if seen[name] {
				continue
			}
			seen[name] = true
			names = append(names, name)
		}
	}
	return names
}
