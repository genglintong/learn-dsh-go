package learn

import "slices"

func ModelUse(id string, offered, known []string, denied map[string]string) string {
	if reason := denied[id]; reason != "" {
		return reason
	}
	if slices.Contains(offered, id) {
		return "可选"
	}
	if slices.Contains(known, id) {
		return "沿用内建能力"
	}
	return "直通"
}
