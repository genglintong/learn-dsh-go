package learn

import "strings"

type SearchEnd struct {
	Exit          int
	Aborted, Lost bool
	ErrText       string
}

// Call this after both pipes have been drained. A nonempty result names
// either an error or the next action for the parser.
func InspectExit(r SearchEnd) string {
	if r.Aborted {
		return "SEARCH_ABORTED"
	}
	if r.Exit != 0 && r.Exit != 1 {
		detail := strings.ToLower(r.ErrText)
		if strings.Contains(detail, "regex parse error") || strings.Contains(detail, "error parsing glob") {
			return "SEARCH_INVALID_PATTERN"
		}
		return "SEARCH_FAILED"
	}
	if r.Lost {
		return "SEARCH_RAW_OUTPUT_OVERFLOW"
	}
	if r.Exit == 1 {
		return "empty"
	}
	return "parse"
}
