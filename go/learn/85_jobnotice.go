package learn

// Completion contains facts at settlement. Notice is the whole candidate
// including its header. A zero wake limit means no configured limit.
type Completion struct {
	KilledByTool, Waiting, Quiet, Idle bool
	Spent, Limit, InlineBytes          int
	Notice                             string
}

func RouteCompletion(c Completion) (route string, inline bool) {
	if c.KilledByTool || c.Waiting {
		return "result", false
	}
	inline = c.InlineBytes > 0 && len(c.Notice) <= c.InlineBytes
	if !c.Quiet && c.Idle && (c.Limit == 0 || c.Spent < c.Limit) {
		return "next-turn", inline
	}
	return "next-step", inline
}
