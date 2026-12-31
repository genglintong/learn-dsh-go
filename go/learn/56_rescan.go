package learn

import (
	"path/filepath"
	"strings"
)

type SkillWrite struct {
	Root, Path           string
	Committed, ReceiptOK bool
}

// RescanSkills checks one known skill root for a direct write/edit.
// The receipt is intentionally irrelevant. PostToolUse may redact it.
func RescanSkills(w SkillWrite) bool {
	if !w.Committed {
		return false
	}
	rel, err := filepath.Rel(w.Root, w.Path)
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	parts := strings.Split(rel, string(filepath.Separator))
	return len(parts) == 1 && strings.HasSuffix(parts[0], ".md") ||
		len(parts) == 2 && parts[1] == "SKILL.md"
}
