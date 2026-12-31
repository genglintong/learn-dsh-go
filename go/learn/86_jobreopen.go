package learn

// JobFact is a simplified journal entry. The id belongs to a notice
// for a delivery, and to the job for a registration or settlement.
type JobFact struct{ Kind, ID, Text string }

func ReopenJobs(log []JobFact) (history []string, canControl bool) {
	seen := map[string]bool{}
	for _, e := range log {
		if e.Kind != "user/message" || seen[e.ID] {
			continue
		}
		seen[e.ID] = true
		history = append(history, e.Text)
	}
	// Handles live in the process-local registry, outside the event log.
	return history, false
}
