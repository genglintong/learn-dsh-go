package learn

import "slices"

// ChooseWeb returns a provider id. A refusal starts with "!" so a
// caller can inspect the decision without creating a network client.
func ChooseWeb(selected, preferred string, ready []string) string {
	if selected != "" {
		if !slices.Contains(ready, selected) {
			return "!missing"
		}
		return selected
	}
	if preferred != "" && slices.Contains(ready, preferred) {
		return preferred
	}
	switch len(ready) {
	case 0:
		return "!unavailable"
	case 1:
		return ready[0]
	default:
		return "!ambiguous"
	}
}
