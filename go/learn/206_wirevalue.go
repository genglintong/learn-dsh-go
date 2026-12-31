package learn

import "strings"

func HeaderReady(text string) bool {
	body := strings.TrimSpace(text)
	if body == "" {
		return false
	}
	for _, r := range body {
		if r < '!' || r > '~' {
			return false
		}
	}
	return true
}
