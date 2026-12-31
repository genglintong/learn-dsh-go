package learn

import "strings"

// The exercise receives pre-cleaned text. A sequence number may be zero.
type PromptEvent struct {
	Seq          int
	Source, Text string
}

func PickPrompt(events []PromptEvent, hasTitle bool) int {
	if hasTitle {
		return -1
	}
	for _, event := range events {
		if event.Source != "user" {
			continue
		}
		if strings.TrimSpace(event.Text) != "" {
			return event.Seq
		}
	}
	return -1
}
