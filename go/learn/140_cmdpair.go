package learn

type CommandLog struct{ Kind, ID, Name, Text string }

func PairCommand(rows []CommandLog, want string) (string, bool) {
	running := false
	for _, row := range rows {
		if row.ID != want {
			continue
		}
		switch row.Kind {
		case "run":
			running = true
		case "done":
			if running {
				return row.Text, true
			}
		}
	}
	return "", false
}
