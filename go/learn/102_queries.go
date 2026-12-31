package learn

import "strings"

func PrepareQueries(raw []string, limit int) ([]string, bool) {
	if len(raw) == 0 || len(raw) > limit {
		return nil, false
	}
	seen := make(map[string]bool)
	var ready []string
	for _, query := range raw {
		if strings.TrimSpace(query) == "" {
			return nil, false
		}
		if seen[query] {
			continue
		}
		seen[query] = true
		ready = append(ready, query)
	}
	return ready, true
}
