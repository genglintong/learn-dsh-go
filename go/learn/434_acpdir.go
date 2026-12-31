package learn

import "path/filepath"

// Both paths here come from the absolute-path branch of the protocol.
func MatchCounter(saved, requested string, physical map[string]string) bool {
	if !filepath.IsAbs(saved) || !filepath.IsAbs(requested) {
		return false
	}
	a, okA := physical[saved]
	b, okB := physical[requested]
	if okA && okB {
		return a == b
	}
	return filepath.Clean(saved) == filepath.Clean(requested)
}
