package learn

// Permission and body belong to the file version actually read.
type SkillFile struct {
	Name, Body string
	Model      bool
}

// LookupSkill uses the locator from the winning summary. A renamed file
// invalidates the old entry, but must never supply its body to the old name.
func LookupSkill(index SkillSummary, read func(string) (SkillFile, bool), forget func(string)) (string, string) {
	if !index.Model {
		return "", "SKILL_NOT_MODEL_INVOCABLE"
	}
	doc, ok := read(index.From)
	if !ok {
		return "", "SKILL_NOT_FOUND"
	}
	if doc.Name != index.Name {
		forget(index.From)
		return "", "SKILL_NOT_FOUND"
	}
	if !doc.Model {
		return "", "SKILL_NOT_MODEL_INVOCABLE"
	}
	return doc.Body, ""
}
