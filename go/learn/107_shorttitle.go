package learn

import "strings"

func ShortTitle(text string, words, limit int) string {
	if words < 1 || limit < 1 {
		return ""
	}
	parts := strings.Fields(text)
	joined := strings.Join(parts[:min(words, len(parts))], " ")
	end := 0
	for _, r := range joined {
		n := len(string(r))
		if end+n > limit {
			break
		}
		end += n
	}
	return strings.TrimSpace(joined[:end])
}
