package learn

import (
	"dsh-lesson/harness"
	"errors"
)

// Keep a contiguous suffix of complete turns. This exercise counts messages,
// not tokens. The SDK additionally tracks usage and compaction replacements.
func Window(history []harness.Record, budget int) ([]harness.Message, error) {
	start := len(history)
	for start > 0 {
		cost := len(history[start-1].Messages)
		if cost > budget {
			break
		}
		budget -= cost
		start--
	}
	if len(history) > 0 && start == len(history) {
		return nil, errors.New("latest turn does not fit")
	}
	var messages []harness.Message
	for _, record := range history[start:] {
		messages = append(messages, record.Messages...)
	}
	return messages, nil
}
