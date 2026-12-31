package learn

import "slices"

func RequiredKeys(root string, properties, required []string) bool {
	if root != "object" {
		return false
	}
	for _, key := range required {
		if !slices.Contains(properties, key) {
			return false
		}
	}
	return true
}
