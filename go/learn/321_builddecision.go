package learn

import "maps"

func ApprovePending(current map[string]string, names []string) (map[string]string, bool) {
	for _, name := range names {
		if current[name] != "待定" {
			return current, false
		}
	}
	out := maps.Clone(current)
	for _, name := range names {
		out[name] = "同意"
	}
	return out, true
}
