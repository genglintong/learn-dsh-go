package learn

import (
	"strings"
	"unicode"
)

// FindLine matches one line. Indices inside the matcher are zero-based.
// Prefer the strongest pass, then the first candidate within that pass.
func FindLine(lines []string, want string, start int, eof bool) int {
	if len(lines) == 0 || start < 0 {
		return -1
	}
	if eof {
		start = len(lines) - 1
	}
	passes := []func(string) string{
		func(s string) string { return s },
		func(s string) string { return strings.TrimRightFunc(s, unicode.IsSpace) },
		strings.TrimSpace,
	}
	for _, normalize := range passes {
		expected := normalize(want)
		for i := start; i < len(lines); i++ {
			if normalize(lines[i]) == expected {
				return i
			}
		}
	}
	return -1
}
