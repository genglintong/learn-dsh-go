package learn

import "strings"

type GuideFile struct{ Dir, Name, Body string }

// GuideFiles receives candidates in discovery order. The original body is
// kept for display, even though comparison ignores surrounding whitespace.
func GuideFiles(files []GuideFile) []GuideFile {
	type key struct{ group, trimmed string }
	seen := map[key]bool{}
	var kept []GuideFile
	for _, doc := range files {
		group := doc.Dir
		if group == "agents-global" {
			group = "user-global"
		}
		k := key{group, strings.TrimSpace(doc.Body)}
		if seen[k] {
			continue
		}
		seen[k] = true
		kept = append(kept, doc)
	}
	return kept
}
