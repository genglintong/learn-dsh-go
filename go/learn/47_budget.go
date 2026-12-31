package learn

import "unicode/utf8"

// FitRule includes the cost of the frame supplied by the caller. It assumes
// frame length grows monotonically with prefix length.
func FitRule(text string, maxBytes int, frame func(string) string) (string, bool) {
	if len(frame("")) > maxBytes {
		return "", false
	}
	low, high := 0, len(text)
	best := ""
	for low <= high {
		mid := low + (high-low)/2
		end := mid
		for end > 0 && end < len(text) && !utf8.RuneStart(text[end]) {
			end--
		}
		prefix := text[:end]
		if len(frame(prefix)) <= maxBytes {
			best = prefix
			low = mid + 1
		} else {
			high = mid - 1
		}
	}
	return best, true
}
