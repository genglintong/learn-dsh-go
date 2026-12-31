package learn

import "maps"

// A nil layer makes no statement. A non-nil layer supplies the whole config.
func ApplySettings(base map[string]string, layers ...map[string]string) map[string]string {
	current := maps.Clone(base)
	for _, layer := range layers {
		if layer == nil {
			continue
		}
		current = maps.Clone(layer)
	}
	return current
}
