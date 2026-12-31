package learn

import "strings"

type ProposedInput struct {
	Enter    bool
	Checked  string
	Messages []string
}

// Only messages already in hand are inspected. A notice arriving in check()
// waits in the caller's queue. The directory snapshot is evaluated on entry.
func ProposeInput(queue *[]string, user string, check func(string) (bool, string), snapshot func() string) ProposedInput {
	claimed := *queue
	*queue = nil
	if user != "" {
		claimed = append(claimed, user)
	}
	var result ProposedInput
	hint := ""
	if len(claimed) > 0 {
		result.Checked = strings.Join(claimed, "")
		allowed, extra := check(result.Checked)
		if !allowed {
			return result
		}
		hint = extra
	}
	result.Enter = true
	result.Messages = claimed
	if current := snapshot(); current != "" {
		result.Messages = append(result.Messages, current)
	}
	if hint != "" {
		result.Messages = append(result.Messages, hint)
	}
	return result
}
