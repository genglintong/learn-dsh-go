package learn

// PendingCalls holds only unanswered calls, in assistant declaration order.
type ReadBoundary struct {
	Live, Turn, Step bool
	PendingCalls     []bool
}

func ClosingEvents(b ReadBoundary) []string {
	if b.Live || !b.Turn {
		return nil
	}
	var suffix []string
	for _, started := range b.PendingCalls {
		result := "not-started"
		if started {
			result = "outcome-unknown"
		}
		suffix = append(suffix, result)
	}
	if b.Step {
		suffix = append(suffix, "step/end")
	}
	return append(suffix, "turn/end")
}
