package learn

import "slices"

func AllowedEffects(calls []string) []string {
	end := len(calls)
	for i, name := range calls {
		if name == "recorded" {
			end = i + 1
			break
		}
	}
	return slices.Clone(calls[:end])
}
