package learn

type RunFrame struct {
	Seq         int
	Owner, Kind string
}

func RunWindow(id string, first int, events []RunFrame) []string {
	var seen []string
	started := false
	for _, e := range events {
		if e.Owner != id || e.Seq < first {
			continue
		}
		if e.Kind == "start" {
			started = true
		}
		if started {
			seen = append(seen, e.Kind)
		}
	}
	return seen
}
