package learn

import "strings"

func FeedbackEntry(form bool, text, category string) (map[string]string, bool) {
	note := strings.TrimSpace(text)
	if !form && note == "" {
		return nil, false
	}
	entry := map[string]string{}
	if note != "" {
		entry["text"] = note
	}
	if form && category != "" {
		entry["category"] = category
	}
	return entry, true
}
