package learn

import "strings"

func KeyDecision(raw string) string {
	if raw == "" {
		return "MISSING_CREDENTIAL"
	}
	value := strings.TrimSpace(raw)
	if value == "" {
		return "INVALID_CREDENTIAL"
	}
	for _, c := range value {
		if c < '!' || c > '~' {
			return "INVALID_CREDENTIAL"
		}
	}
	return "ready"
}
