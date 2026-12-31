package learn

import "maps"

func AfterProgram(old map[string]int, bindings map[string]*int) map[string]int {
	next := maps.Clone(old)
	if next == nil {
		next = map[string]int{}
	}
	for k, v := range bindings {
		if v != nil {
			next[k] = *v
		}
	}
	return next
}
