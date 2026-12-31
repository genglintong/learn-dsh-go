package learn

type ProgramEvent struct{ Kind, Call, Text string }

func ProgramHistory(events []ProgramEvent) []string {
	pending := map[string]bool{}
	var history []string
	for _, e := range events {
		switch e.Kind {
		case "tool/call":
			pending[e.Call] = true
		case "tool/result":
			if pending[e.Call] {
				delete(pending, e.Call)
				history = append(history, e.Text)
			}
		}
	}
	return history
}
