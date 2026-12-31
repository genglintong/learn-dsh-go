package learn

import "maps"

func MergeSetting(base, current, patch map[string]string, replace bool) map[string]string {
	start := current
	if replace {
		start = base
	}
	out := map[string]string{}
	maps.Copy(out, start)
	maps.Copy(out, patch)
	return out
}
