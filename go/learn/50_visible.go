package learn

type RuleEvent struct {
	Baseline, Version string
	Hidden            bool
}

// RuleAfterResume replays retained events only. A changed identity starts
// a complete replacement, which is meaningful even when the new body is empty.
func RuleAfterResume(history []RuleEvent, identity, version string) string {
	var baseline, current string
	for _, event := range history {
		if event.Hidden {
			continue
		}
		if event.Baseline != "" {
			baseline = event.Baseline
		}
		current = event.Version
	}
	switch {
	case baseline == "" && version == "":
		return "none"
	case baseline == "":
		return "baseline"
	case baseline != identity:
		return "reset"
	case current == version:
		return "none"
	case version == "":
		return "remove"
	case current == "":
		return "set"
	default:
		return "replace"
	}
}
