package learn

type ExportEvent struct{ Kind, ID, Text string }

func ResultOrder(rows []ExportEvent) []string {
	var out []string
	slots := map[string]int{}
	for _, e := range rows {
		switch e.Kind {
		case "start":
			clear(slots)
		case "call":
			slots[e.ID] = len(out)
			out = append(out, "pending")
		case "result":
			pos, ok := slots[e.ID]
			if ok {
				out[pos] = e.Text
			} else {
				out = append(out, "unknown")
			}
		}
	}
	return out
}
