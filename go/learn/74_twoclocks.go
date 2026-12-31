package learn

// The tool results are settled first. A repeated-call notice is an inbox
// item. The task snapshot is added to the next step after it is accepted.
func NextInput(results []string, inbox []string, tasks TodoClock, interval int, allowed, accepted bool) []string {
	if !accepted {
		return nil
	}
	out := append([]string(nil), results...)
	out = append(out, inbox...)
	if allowed && tasks.Open && tasks.Replies >= interval {
		out = append(out, "todo-reminder")
	}
	return out
}
