package learn

import "strings"

// SplitSkillHeader isolates the YAML input. The Markdown body can contain
// any number of horizontal rules. Leave its line endings alone.
func SplitSkillHeader(raw string) (header, body string, ok bool) {
	open, tail, found := strings.Cut(raw, "\n")
	if !found || strings.TrimSuffix(open, "\r") != "---" {
		return "", "", false
	}
	rest := tail
	for {
		line, next, more := strings.Cut(rest, "\n")
		if strings.TrimSuffix(line, "\r") == "---" {
			return tail[:len(tail)-len(rest)], next, true
		}
		if !more {
			return "", "", false
		}
		rest = next
	}
}
