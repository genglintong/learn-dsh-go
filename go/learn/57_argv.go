package learn

import "strings"

// A file selector is a single positive glob. Commas inside an alternation
// belong to the glob, not to a list of unrelated selectors.
func OneGlob(filter string) bool {
	if filter == "" {
		return true
	}
	if strings.TrimSpace(filter) == "" || strings.HasPrefix(filter, "!") {
		return false
	}
	depth := 0
	for _, r := range filter {
		switch r {
		case '{':
			depth++
		case '}':
			depth = max(0, depth-1)
		case ',':
			if depth == 0 {
				return false
			}
		}
	}
	return true
}

// Return argument cells, without the host-selected executable.
func GrepArgs(pattern, filter, root string) ([]string, bool) {
	if pattern == "" || !OneGlob(filter) {
		return nil, false
	}
	args := []string{"--no-config", "--json", "--regexp=" + pattern}
	if filter != "" {
		args = append(args, "--glob="+filter)
	}
	if root != "" {
		args = append(args, "--", root)
	}
	return args, true
}
