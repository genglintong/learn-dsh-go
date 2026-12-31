package learn

func AgentSlots(cores, configured int) int {
	if configured > 0 {
		return configured
	}
	remaining := cores - 2
	return min(16, max(1, remaining))
}
