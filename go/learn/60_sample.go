package learn

import "strings"

// Input paths are relative to the search root, in ascending mtime order.
func SpreadPaths(paths []string, limit int) []string {
	if limit >= len(paths) {
		return paths
	}
	if limit <= 0 {
		return nil
	}
	var order []string
	groups := map[string][]string{}
	for _, path := range paths {
		key, _, _ := strings.Cut(path, "/")
		if len(groups[key]) == 0 {
			order = append(order, key)
		}
		groups[key] = append(groups[key], path)
	}
	count := map[string]int{}
	for remaining := limit; remaining > 0; {
		for _, key := range order {
			if count[key] < len(groups[key]) {
				count[key]++
				remaining--
			}
			if remaining == 0 {
				break
			}
		}
	}
	var keep []string
	for _, key := range order {
		keep = append(keep, groups[key][:count[key]]...)
	}
	return keep
}
