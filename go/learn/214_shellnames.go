package learn

import "strings"

func PublicNames(names []string, blocked string) []string {
	var out []string
	for _, name := range names {
		if strings.EqualFold(name, blocked) {
			continue
		}
		out = append(out, name)
	}
	return out
}
