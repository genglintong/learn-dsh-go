package learn

import "unicode/utf16"

// WebPrefix returns the longest intact prefix that fits limit code units.
func WebPrefix(text string, limit int) (string, bool) {
	used := 0
	for offset, r := range text {
		width := utf16.RuneLen(r)
		if used+width > limit {
			return text[:offset], true
		}
		used += width
	}
	return text, false
}
