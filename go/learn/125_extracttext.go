package learn

import "strings"

type SearchBlock struct{ Kind, Body, Name string }

func IndexWords(blocks []SearchBlock) string {
	var lines []string
	add := func(s string) {
		if value := strings.TrimSpace(s); value != "" {
			lines = append(lines, value)
		}
	}
	for _, b := range blocks {
		switch b.Kind {
		case "text":
			add(b.Body)
		case "tool-call":
			add(b.Name)
			add(b.Body)
		}
	}
	return strings.Join(lines, "\n")
}
