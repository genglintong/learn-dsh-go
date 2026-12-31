package learn

// A slot is the combination of a directory and an instruction filename.
// The empty digest means absent, not an empty file (which has a digest).
type RuleProbe struct {
	Slot, Old, Current string
	Unavailable        bool
}

type Revision struct{ Slot, Action string }

func ReviseGroup(group []RuleProbe) []Revision {
	var staged []Revision
	for _, doc := range group {
		if doc.Unavailable {
			return nil
		}
		if doc.Old == doc.Current {
			continue
		}
		action := "replace"
		if doc.Current == "" {
			action = "remove"
		} else if doc.Old == "" {
			action = "set"
		}
		staged = append(staged, Revision{doc.Slot, action})
	}
	return staged
}
