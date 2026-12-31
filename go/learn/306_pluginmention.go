package learn

import "unicode/utf16"

func MentionSpan(prefix, markup string) (int, int) {
	start := len(utf16.Encode([]rune(prefix)))
	width := len(utf16.Encode([]rune(markup)))
	return start, start + width
}
