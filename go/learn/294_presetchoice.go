package learn

import "slices"

func ResolvePresetID(explicit, personal, deployed string, known []string) string {
	for _, id := range []string{explicit, personal, deployed} {
		if id == "" {
			continue
		}
		if !slices.Contains(known, id) {
			return "未找到"
		}
		return id
	}
	return "未指定"
}
