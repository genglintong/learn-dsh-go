package learn

import "strings"

func OverlayPairs(base, extra []string) []string {
	values := map[string]string{}
	var keys []string
	for _, set := range [][]string{base, extra} {
		for _, pair := range set {
			name, value, ok := strings.Cut(pair, "=")
			name = strings.TrimSpace(name)
			if !ok || name == "" {
				continue
			}
			if _, exists := values[name]; !exists {
				keys = append(keys, name)
			}
			values[name] = strings.TrimSpace(value)
		}
	}
	var out []string
	for _, name := range keys {
		out = append(out, name+"="+values[name])
	}
	return out
}
