package learn

import "slices"

func RegistryFallback(first string, known []string) []string {
	out := []string{first}
	if !slices.Contains(known, first) {
		return out
	}
	for _, next := range known {
		if !slices.Contains(out, next) {
			out = append(out, next)
		}
	}
	return out
}
