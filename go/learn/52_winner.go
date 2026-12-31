package learn

type SkillSummary struct {
	Name, From string
	Rank       int
	Model      bool
}

// PickSkill keeps the first definition at equal rank, then checks access.
func PickSkill(docs []SkillSummary, name string) (SkillSummary, string) {
	var best SkillSummary
	for _, doc := range docs {
		if doc.Name != name {
			continue
		}
		if best.Name == "" || doc.Rank < best.Rank {
			best = doc
		}
	}
	switch {
	case best.Name == "":
		return best, "SKILL_NOT_FOUND"
	case !best.Model:
		return best, "SKILL_NOT_MODEL_INVOCABLE"
	default:
		return best, ""
	}
}
