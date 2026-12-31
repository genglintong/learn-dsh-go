package learn

// Two observations are independent. The journal can confirm that a
// tool started and still have no durable record of its result.
type ToolAttempt struct {
	ID       string
	StartSeq int
	Settled  bool
}

type MissingResult struct {
	ID       string
	StartSeq int
	Code     string
}

// CloseCalls builds journal entries. It has no handle for executing tools.
func CloseCalls(attempts []ToolAttempt) []MissingResult {
	var out []MissingResult
	for _, call := range attempts {
		if call.Settled {
			continue
		}
		code := "TOOL_NOT_STARTED"
		if call.StartSeq > 0 {
			code = "TOOL_OUTCOME_UNKNOWN"
		}
		out = append(out, MissingResult{ID: call.ID, Code: code, StartSeq: call.StartSeq})
	}
	return out
}
