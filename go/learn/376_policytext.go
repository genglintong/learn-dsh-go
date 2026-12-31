package learn

import "strings"

func PolicyPreview(mode, approval string, extra []string) string {
	parts := []string{mode}
	if mode == "workspace-write" {
		seen := map[string]bool{}
		for _, dir := range extra {
			if !seen[dir] {
				parts = append(parts, dir)
				seen[dir] = true
			}
		}
	}
	return strings.Join(parts, " ") + " / " + approval
}
