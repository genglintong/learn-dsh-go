package learn

import "unicode/utf8"

func TrimPreview(text string, limit int) (string, bool) {
	if limit >= len(text) {
		return text, false
	}
	if limit < 0 {
		limit = 0
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit], true
}
