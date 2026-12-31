package learn

import "slices"

// Rows are sorted name + normalized description pairs, never full instructions.
type SkillList struct {
	Rows       [][2]string
	Incomplete bool
}

// A nil visible list means there is no catalog on the current surface.
// A pointer to an empty list means an explicit withdrawal is visible.
func PublishSkills(published bool, visible *SkillList, next SkillList) string {
	if visible != nil && visible.Incomplete == next.Incomplete && slices.Equal(visible.Rows, next.Rows) {
		return "skip"
	}
	if published {
		return "replace"
	}
	if !next.Incomplete && len(next.Rows) == 0 {
		return "skip"
	}
	return "first"
}
