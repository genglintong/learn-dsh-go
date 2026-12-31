package learn

import "maps"

func MergeBuildQueue(current map[string]string, names []string) map[string]string {
	out := map[string]string{}
	maps.Copy(out, current)
	for _, name := range names {
		if _, known := out[name]; !known {
			out[name] = "待定"
		}
	}
	return out
}
