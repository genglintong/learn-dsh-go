package learn

import "strings"

func InspectPrefix(s string, maximum int) string {
	budget := maximum - 4
	var kept strings.Builder
	for _, r := range s {
		cost := len(string(r))
		switch r {
		case '\\', '"', '\b', '\t', '\n', '\f', '\r':
			cost = 2
		default:
			if r < 32 {
				cost = 6
			}
		}
		if cost > budget {
			break
		}
		kept.WriteRune(r)
		budget -= cost
	}
	return kept.String()
}
